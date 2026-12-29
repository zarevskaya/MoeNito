package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"moenito/hub/internal/domain"
	"moenito/hub/internal/hubstate"
	"moenito/hub/internal/repository"
	"moenito/shared/model"
)

type AgentService struct {
	agents     *repository.AgentRepo
	metrics    *repository.MetricsRepo
	connEvents *repository.ConnEventRepo
	state      *hubstate.Registry
}

func NewAgentService(agents *repository.AgentRepo, metrics *repository.MetricsRepo, state *hubstate.Registry) *AgentService {
	return &AgentService{agents: agents, metrics: metrics, state: state}
}

func (s *AgentService) SetConnEvents(repo *repository.ConnEventRepo) {
	s.connEvents = repo
}

type CreatedAgent struct {
	Agent          domain.Agent `json:"agent"`
	Token          string       `json:"token"`
	ComposeSnippet string       `json:"compose_snippet"`
}

func (s *AgentService) Create(ctx context.Context, name, hubWSURL, version string) (*CreatedAgent, error) {
	name = strings.TrimSpace(name)
	if len(name) < 1 || len(name) > 64 {
		return nil, errors.New("le nom du serveur doit contenir entre 1 et 64 caractères")
	}
	idBytes := make([]byte, 8)
	tokBytes := make([]byte, 24)
	if _, err := rand.Read(idBytes); err != nil {
		return nil, err
	}
	if _, err := rand.Read(tokBytes); err != nil {
		return nil, err
	}
	id := hex.EncodeToString(idBytes)
	rawToken := "mnt_" + hex.EncodeToString(tokBytes)
	now := time.Now().Unix()

	ag := domain.Agent{
		ID:           id,
		Name:         name,
		TokenHash:    HashToken(rawToken),
		TokenPrefix:  rawToken[:12] + "…",
		Capabilities: []string{},
		Status:       "pending",
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := s.agents.Create(ctx, ag); err != nil {
		return nil, err
	}
	return &CreatedAgent{
		Agent:          ag,
		Token:          rawToken,
		ComposeSnippet: BuildAgentCompose(name, hubWSURL, rawToken, version),
	}, nil
}

func (s *AgentService) ListWithLatest(ctx context.Context) ([]domain.Agent, error) {
	list, err := s.agents.List(ctx)
	if err != nil {
		return nil, err
	}
	var missingIDs []string
	for i := range list {
		if live := s.state.GetLatest(list[i].ID); live != nil {
			list[i].Latest = live
			list[i].Extensions = s.state.GetExtensions(list[i].ID)
		} else {
			missingIDs = append(missingIDs, list[i].ID)
		}
		if s.state.IsOnline(list[i].ID) {
			list[i].Status = "online"
		}
	}
	if len(missingIDs) > 0 {
		if snapshots, err := s.metrics.LatestSystemBatch(ctx, missingIDs); err == nil {
			for i := range list {
				if list[i].Latest == nil {
					if snap, ok := snapshots[list[i].ID]; ok && snap.Metrics != nil {
						list[i].Latest = snap.Metrics
						list[i].Extensions = snap.Extensions
					}
				}
			}
		}
	}
	s.attachUptimes(ctx, list)
	return list, nil
}

func (s *AgentService) Get(ctx context.Context, id string) (*domain.Agent, error) {
	a, err := s.agents.GetByID(ctx, id)
	if err != nil || a == nil {
		return a, err
	}
	if live := s.state.GetLatest(a.ID); live != nil {
		a.Latest = live
		a.Extensions = s.state.GetExtensions(a.ID)
	} else if dbLatest, dbExts, err := s.metrics.LatestSystem(ctx, a.ID); err == nil && dbLatest != nil {
		a.Latest = dbLatest
		a.Extensions = dbExts
	}
	if s.state.IsOnline(a.ID) {
		a.Status = "online"
	}
	slice := []domain.Agent{*a}
	s.attachUptimes(ctx, slice)
	*a = slice[0]
	return a, nil
}

func (s *AgentService) attachUptimes(ctx context.Context, list []domain.Agent) {
	if s.connEvents == nil || len(list) == 0 {
		return
	}
	now := time.Now().Unix()
	cut30 := now - 30*86400
	cut7 := now - 7*86400
	downtimes, err := s.connEvents.ListDowntimesSince(ctx, cut30)
	if err != nil {
		return
	}
	for i := range list {
		ag := &list[i]
		if ag.Status == "pending" || ag.CreatedAt <= 0 {
			continue
		}
		intervals := append([]repository.DowntimeInterval(nil), downtimes[ag.ID]...)
		if ag.Status == "offline" && ag.LastSeenAt > 0 && now > ag.LastSeenAt {
			intervals = append(intervals, repository.DowntimeInterval{Start: ag.LastSeenAt, End: now})
		}
		u7 := calcUptimePct(ag.CreatedAt, cut7, now, intervals)
		u30 := calcUptimePct(ag.CreatedAt, cut30, now, intervals)
		ag.Uptime7d = &u7
		ag.Uptime30d = &u30
	}
}

func calcUptimePct(createdAt, winStart, now int64, intervals []repository.DowntimeInterval) float64 {
	start := winStart
	if createdAt > start {
		start = createdAt
	}
	total := now - start
	if total <= 0 {
		return 100
	}
	var down int64
	for _, iv := range intervals {
		s := iv.Start
		e := iv.End
		if s < start {
			s = start
		}
		if e > now {
			e = now
		}
		if e > s {
			down += e - s
		}
	}
	if down >= total {
		return 0
	}
	pct := float64(total-down) * 100.0 / float64(total)
	// Arrondi au dixième
	return float64(int64(pct*10+0.5)) / 10.0
}

func (s *AgentService) Rename(ctx context.Context, id, name string) error {
	name = strings.TrimSpace(name)
	if len(name) < 1 || len(name) > 64 {
		return errors.New("nom invalide")
	}
	return s.agents.Rename(ctx, id, name, time.Now().Unix())
}

func (s *AgentService) UpdateProfile(ctx context.Context, id string, name *string, notes *string, tags *[]string, excl *domain.AlertExclusions) error {
	if name != nil {
		trimmed := strings.TrimSpace(*name)
		if len(trimmed) < 1 || len(trimmed) > 64 {
			return errors.New("le nom du serveur doit contenir entre 1 et 64 caractères")
		}
		name = &trimmed
	}
	if notes != nil {
		trimmed := strings.TrimSpace(*notes)
		if len(trimmed) > 2000 {
			trimmed = trimmed[:2000]
		}
		notes = &trimmed
	}
	if tags != nil {
		clean := cleanStringList(*tags, 24, 8)
		tags = &clean
	}
	if excl != nil {
		cleaned := domain.AlertExclusions{
			Disks:      cleanStringList(excl.Disks, 128, 32),
			Containers: cleanStringList(excl.Containers, 128, 64),
		}
		excl = &cleaned
	}
	return s.agents.UpdateProfile(ctx, id, name, notes, tags, excl, time.Now().Unix())
}

func cleanStringList(in []string, maxLen, maxItems int) []string {
	seen := make(map[string]struct{})
	out := make([]string, 0, len(in))
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if len(s) > maxLen {
			s = s[:maxLen]
		}
		low := strings.ToLower(s)
		if _, ok := seen[low]; ok {
			continue
		}
		seen[low] = struct{}{}
		out = append(out, s)
		if len(out) >= maxItems {
			break
		}
	}
	return out
}

func (s *AgentService) SetMaintenance(ctx context.Context, id string, durationMinutes int, untilTS int64) (int64, error) {
	now := time.Now().Unix()
	var until int64
	if untilTS > 0 {
		until = untilTS
	} else if durationMinutes > 0 {
		if durationMinutes > 7*24*60 {
			durationMinutes = 7 * 24 * 60
		}
		until = now + int64(durationMinutes)*60
	} else {
		until = 0
	}
	if err := s.agents.SetMaintenance(ctx, id, until, now); err != nil {
		return 0, err
	}
	return until, nil
}

func (s *AgentService) Delete(ctx context.Context, id string) error {
	s.state.Remove(id)
	return s.agents.Delete(ctx, id)
}

func (s *AgentService) QueryMetrics(ctx context.Context, agentID, rangeKey string) ([]domain.MetricPoint, error) {
	return s.metrics.QuerySeries(ctx, agentID, rangeKey, time.Now().Unix())
}

func (s *AgentService) ListContainers(ctx context.Context, agentID string) ([]model.ContainerStat, error) {
	return s.metrics.ListContainers(ctx, agentID)
}

func BuildAgentCompose(name, hubWSURL, token, version string) string {
	if strings.TrimSpace(hubWSURL) == "" {
		hubWSURL = "wss://votre-hub.exemple.fr/ws/agent"
	}
	_ = version
	return fmt.Sprintf(`name: moenito-agent

services:
  moenito-agent:
    image: ghcr.io/zarevskaya/moenito-agent:latest
    container_name: moenito-agent
    restart: unless-stopped
    read_only: true
    security_opt:
      - no-new-privileges:true
    cap_drop:
      - ALL
    environment:
      MOENITO_HUB_URL: %q
      MOENITO_AGENT_TOKEN: %q
      MOENITO_HOSTNAME: %q
      MOENITO_INTERVAL_SEC: "10"
      HOST_PROC: /host/proc
      HOST_SYS: /host/sys
      # Pour utiliser docker-socket-proxy à la place du socket brut :
      # MOENITO_DOCKER_HOST: tcp://docker-socket-proxy:2375
    volumes:
      # Disque OS (/) + tous les disques montés sur l'hôte (/srv, /mnt, /media, /home…) :
      - /:/host/root:ro,rslave
      - /proc:/host/proc:ro
      - /sys:/host/sys:ro
      # Détection lecture seule des mises à jour OS (Debian / Ubuntu / OMV) :
      - /var/lib/dpkg:/host/var/lib/dpkg:ro
      - /var/lib/apt/lists:/host/var/lib/apt/lists:ro
      # Optionnel : mises à jour OS & redémarrage via moenito-updater :
      - /run/moenito:/run/moenito
      # Optionnel (supprimez cette ligne si Docker n'est pas installé) :
      - /var/run/docker.sock:/var/run/docker.sock:ro
    networks:
      - moenito-agent-net

networks:
  moenito-agent-net:
    driver: bridge
`, hubWSURL, token, name)
}
