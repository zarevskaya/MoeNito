package service

import (
	"context"
	"crypto/subtle"
	"time"

	"moenito/hub/internal/domain"
	"moenito/hub/internal/hubstate"
	"moenito/hub/internal/repository"
	"moenito/shared/protocol"
)

type IngestService struct {
	agents  *repository.AgentRepo
	metrics *repository.MetricsRepo
	alerts  *AlertService
	state   *hubstate.Registry
	bus     *EventBus
}

func NewIngestService(agents *repository.AgentRepo, metrics *repository.MetricsRepo, alerts *AlertService, state *hubstate.Registry, bus *EventBus) *IngestService {
	return &IngestService{agents: agents, metrics: metrics, alerts: alerts, state: state, bus: bus}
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
	s.state.SetOnline(ag.ID, true)
	s.state.Broadcast("status", map[string]any{"agent_id": ag.ID, "status": "online", "ts": now})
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

func (s *IngestService) MarkOffline(ctx context.Context, ag domain.Agent) {
	now := time.Now().Unix()
	s.state.SetOnline(ag.ID, false)
	_ = s.agents.SetStatus(ctx, ag.ID, "offline", now)
	s.state.Broadcast("status", map[string]any{"agent_id": ag.ID, "status": "offline", "ts": now})
	if s.bus != nil {
		s.bus.Publish(domain.Event{
			Type:      domain.EventAgentOffline,
			Severity:  "warning",
			AgentID:   ag.ID,
			AgentName: ag.Name,
			Title:     "Serveur hors ligne : " + ag.Name,
			Message:   "La connexion de l'agent a été interrompue.",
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
