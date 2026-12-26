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
	agents  *repository.AgentRepo
	metrics *repository.MetricsRepo
	state   *hubstate.Registry
}

func NewAgentService(agents *repository.AgentRepo, metrics *repository.MetricsRepo, state *hubstate.Registry) *AgentService {
	return &AgentService{agents: agents, metrics: metrics, state: state}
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
	return a, nil
}

func (s *AgentService) Rename(ctx context.Context, id, name string) error {
	name = strings.TrimSpace(name)
	if len(name) < 1 || len(name) > 64 {
		return errors.New("nom invalide")
	}
	return s.agents.Rename(ctx, id, name, time.Now().Unix())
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
	version = strings.TrimPrefix(strings.TrimSpace(version), "v")
	if version == "" {
		version = "0.8.9"
	}
	return fmt.Sprintf(`name: moenito-agent

services:
  moenito-agent:
    image: ghcr.io/zarevskaya/moenito-agent:%s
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
`, version, hubWSURL, token, name)
}
