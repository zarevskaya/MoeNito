package service

import (
	"context"
	"crypto/subtle"
	"fmt"
	"sync"
	"time"

	"moenito/hub/internal/domain"
	"moenito/hub/internal/hubstate"
	"moenito/hub/internal/repository"
	"moenito/shared/protocol"
)

const DefaultOfflineGrace = 30 * time.Second

type pendingDisconnect struct {
	disconnectedAt int64
	reasonCode     string
	reasonText     string
	rawErr         string
	timer          *time.Timer
}

type IngestService struct {
	agents       *repository.AgentRepo
	metrics      *repository.MetricsRepo
	connEvents   *repository.ConnEventRepo
	alerts       *AlertService
	state        *hubstate.Registry
	bus          *EventBus
	offlineGrace time.Duration

	mu             sync.Mutex
	pendingOffline map[string]*pendingDisconnect
	offlineSince   map[string]int64
}

func NewIngestService(agents *repository.AgentRepo, metrics *repository.MetricsRepo, alerts *AlertService, state *hubstate.Registry, bus *EventBus) *IngestService {
	return &IngestService{
		agents:         agents,
		metrics:        metrics,
		alerts:         alerts,
		state:          state,
		bus:            bus,
		offlineGrace:   DefaultOfflineGrace,
		pendingOffline: make(map[string]*pendingDisconnect),
		offlineSince:   make(map[string]int64),
	}
}

func (s *IngestService) SetConnEvents(repo *repository.ConnEventRepo) {
	s.connEvents = repo
}

func (s *IngestService) SetOfflineGrace(d time.Duration) {
	s.mu.Lock()
	s.offlineGrace = d
	s.mu.Unlock()
}

// Close annule les timers de grâce en attente lors de l'arrêt du Hub.
func (s *IngestService) Close() {
	s.mu.Lock()
	for id, pd := range s.pendingOffline {
		if pd.timer != nil {
			pd.timer.Stop()
		}
		delete(s.pendingOffline, id)
	}
	s.mu.Unlock()
}

func (s *IngestService) AuthenticateAgent(ctx context.Context, hello *protocol.HelloPayload) (*domain.Agent, error) {
	if err := protocol.ValidateHello(hello); err != nil {
		return nil, err
	}
	expectedHash := HashToken(hello.Token)
	ag, err := s.agents.GetByTokenHash(ctx, expectedHash)
	if err != nil || ag == nil || subtle.ConstantTimeCompare([]byte(ag.TokenHash), []byte(expectedHash)) != 1 {
		return nil, err
	}
	now := time.Now().Unix()
	ag.Hostname = hello.Hostname
	ag.OS = hello.OS
	ag.Arch = hello.Arch
	ag.Kernel = hello.Kernel
	ag.CPUCores = hello.CPUCores
	ag.MemTotal = hello.MemTotal
	ag.AgentVersion = hello.AgentVersion
	ag.Capabilities = hello.Capabilities
	ag.Status = "online"
	ag.LastSeenAt = now
	ag.UpdatedAt = now
	if err := s.agents.UpdateMeta(ctx, *ag); err != nil {
		return nil, err
	}

	// Vérifie si l'agent se reconnecte pendant son délai de grâce (micro-coupure)
	s.mu.Lock()
	pd, hadPending := s.pendingOffline[ag.ID]
	if hadPending {
		if pd.timer != nil {
			pd.timer.Stop()
		}
		delete(s.pendingOffline, ag.ID)
	}
	offSince, wasOffline := s.offlineSince[ag.ID]
	if wasOffline {
		delete(s.offlineSince, ag.ID)
	}
	s.mu.Unlock()

	s.state.SetOnline(ag.ID, true)
	s.state.Broadcast("status", map[string]any{"agent_id": ag.ID, "status": "online", "ts": now})

	if hadPending {
		dur := now - pd.disconnectedAt
		if dur < 1 {
			dur = 1
		}
		if s.connEvents != nil {
			msg := fmt.Sprintf("Micro-coupure (reconnecté en %s) — %s", formatShortDuration(dur), pd.reasonText)
			_ = s.connEvents.Insert(ctx, repository.ConnectionEvent{
				AgentID:     ag.ID,
				EventType:   "micro_drop",
				Level:       "warn",
				ReasonCode:  pd.reasonCode,
				ReasonText:  msg,
				RawError:    pd.rawErr,
				DurationSec: dur,
				CreatedAt:   now,
			})
		}
		// Pas de fausse notification online/offline pour une micro-coupure
		return ag, nil
	}

	if s.connEvents != nil {
		msg := fmt.Sprintf("Agent connecté (%s, v%s)", ag.OS, ag.AgentVersion)
		var dur int64
		if wasOffline && offSince > 0 && now > offSince {
			dur = now - offSince
			msg = fmt.Sprintf("Serveur de retour en ligne après %s (%s, v%s)", formatShortDuration(dur), ag.OS, ag.AgentVersion)
		}
		_ = s.connEvents.Insert(ctx, repository.ConnectionEvent{
			AgentID:     ag.ID,
			EventType:   "connected",
			Level:       "info",
			ReasonCode:  "connected",
			ReasonText:  msg,
			DurationSec: dur,
			CreatedAt:   now,
		})
	}

	if s.bus != nil {
		s.bus.Publish(domain.Event{
			Type:      domain.EventAgentOnline,
			Severity:  "info",
			AgentID:   ag.ID,
			AgentName: ag.Name,
			Title:     "Serveur en ligne : " + ag.Name,
			Message:   ag.Hostname + " connecté (" + ag.OS + ")",
			Timestamp: now,
		})
	}
	return ag, nil
}

// HandleDisconnect gère une déconnexion WebSocket avec un délai de grâce (30s par défaut)
// pour éviter les fausses alertes lors de micro-coupures réseau ou rechargements de reverse-proxy.
func (s *IngestService) HandleDisconnect(ag domain.Agent, reasonCode, reasonText, rawErr string) {
	if reasonCode == "" {
		reasonCode = "unknown"
	}
	if reasonText == "" {
		reasonText = "La connexion de l'agent a été interrompue."
	}

	s.mu.Lock()
	grace := s.offlineGrace
	if grace <= 0 {
		s.mu.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		s.finalizeOffline(ctx, ag, reasonCode, reasonText, rawErr)
		return
	}

	if prev, ok := s.pendingOffline[ag.ID]; ok && prev.timer != nil {
		prev.timer.Stop()
	}
	pd := &pendingDisconnect{
		disconnectedAt: time.Now().Unix(),
		reasonCode:     reasonCode,
		reasonText:     reasonText,
		rawErr:         rawErr,
	}
	pd.timer = time.AfterFunc(grace, func() {
		s.mu.Lock()
		cur, ok := s.pendingOffline[ag.ID]
		if !ok || cur != pd {
			s.mu.Unlock()
			return
		}
		delete(s.pendingOffline, ag.ID)
		s.mu.Unlock()

		// Si l'agent s'est reconnecté entre-temps, ne rien faire
		if s.state.HasSender(ag.ID) {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		s.finalizeOffline(ctx, ag, pd.reasonCode, pd.reasonText, pd.rawErr)
	})
	s.pendingOffline[ag.ID] = pd
	s.mu.Unlock()
}

func (s *IngestService) MarkOffline(ctx context.Context, ag domain.Agent) {
	s.finalizeOffline(ctx, ag, "unknown", "La connexion de l'agent a été interrompue.", "")
}

func (s *IngestService) finalizeOffline(ctx context.Context, ag domain.Agent, reasonCode, reasonText, rawErr string) {
	now := time.Now().Unix()
	s.mu.Lock()
	s.offlineSince[ag.ID] = now
	s.mu.Unlock()

	s.state.SetOnline(ag.ID, false)
	_ = s.agents.SetStatus(ctx, ag.ID, "offline", now)
	s.state.Broadcast("status", map[string]any{"agent_id": ag.ID, "status": "offline", "ts": now})

	if s.connEvents != nil {
		_ = s.connEvents.Insert(ctx, repository.ConnectionEvent{
			AgentID:    ag.ID,
			EventType:  "disconnected",
			Level:      "err",
			ReasonCode: reasonCode,
			ReasonText: "Serveur hors ligne — " + reasonText,
			RawError:   rawErr,
			CreatedAt:  now,
		})
	}

	if s.bus != nil {
		s.bus.Publish(domain.Event{
			Type:      domain.EventAgentOffline,
			Severity:  "warning",
			AgentID:   ag.ID,
			AgentName: ag.Name,
			Title:     "Serveur hors ligne : " + ag.Name,
			Message:   reasonText,
			Timestamp: now,
		})
	}
}

func (s *IngestService) HandleMetrics(ctx context.Context, ag domain.Agent, ts int64, payload *protocol.MetricsPayload) error {
	if err := protocol.ValidateAndSanitizeMetrics(payload); err != nil {
		return err
	}
	now := time.Now().Unix()
	if ts <= 0 || ts > now+300 || ts < now-3600 {
		ts = now
	}
	if err := s.metrics.InsertRaw(ctx, ag.ID, ts, payload.System, payload.Extensions); err != nil {
		return err
	}
	if err := s.metrics.ReplaceContainers(ctx, ag.ID, payload.Containers, now); err != nil {
		return err
	}
	_ = s.agents.SetStatus(ctx, ag.ID, "online", now)
	s.state.UpdateLatest(ag.ID, ts, payload.System, payload.Extensions, len(payload.Containers))
	if s.alerts != nil {
		s.alerts.EvaluateMetrics(ctx, ag, payload.System, payload.Containers, payload.Extensions, now)
	}
	return nil
}

func formatShortDuration(sec int64) string {
	if sec < 60 {
		return fmt.Sprintf("%d s", sec)
	}
	if sec < 3600 {
		m := sec / 60
		s := sec % 60
		if s == 0 {
			return fmt.Sprintf("%d min", m)
		}
		return fmt.Sprintf("%d min %d s", m, s)
	}
	h := sec / 3600
	m := (sec % 3600) / 60
	return fmt.Sprintf("%d h %d min", h, m)
}
