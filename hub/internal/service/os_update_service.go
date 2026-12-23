package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	"moenito/hub/internal/hubstate"
	"moenito/hub/internal/repository"
	"moenito/shared/protocol"
)

type runningJob struct {
	id     string
	action string
	logs   strings.Builder
}

type OSUpdateService struct {
	jobs   *repository.OSJobRepo
	agents *repository.AgentRepo
	state  *hubstate.Registry

	mu      sync.Mutex
	running map[string]*runningJob // agentID -> active job
}

func NewOSUpdateService(jobs *repository.OSJobRepo, agents *repository.AgentRepo, state *hubstate.Registry) *OSUpdateService {
	return &OSUpdateService{
		jobs:    jobs,
		agents:  agents,
		state:   state,
		running: make(map[string]*runningJob),
	}
}

func (s *OSUpdateService) StartAction(ctx context.Context, agentID, action string) (*repository.OSUpdateJob, error) {
	switch action {
	case protocol.ActionOSCheck, protocol.ActionOSUpgrade, protocol.ActionOSReboot, protocol.ActionOSAutoremove:
	default:
		return nil, errors.New("action OS non supportée")
	}

	ag, err := s.agents.GetByID(ctx, agentID)
	if err != nil || ag == nil {
		return nil, errors.New("serveur introuvable")
	}
	if !s.state.IsOnline(agentID) {
		return nil, errors.New("ce serveur est hors ligne")
	}

	hasCap := false
	for _, c := range ag.Capabilities {
		if c == "os_upgrade" {
			hasCap = true
			break
		}
	}
	if !hasCap {
		return nil, errors.New("le service moenito-updater n'est pas installé sur ce serveur")
	}

	s.mu.Lock()
	if cur, busy := s.running[agentID]; busy && cur != nil && cur.id != "" {
		s.mu.Unlock()
		return nil, errors.New("une opération système est déjà en cours sur ce serveur")
	}
	idBytes := make([]byte, 8)
	_, _ = rand.Read(idBytes)
	jobID := hex.EncodeToString(idBytes)
	s.running[agentID] = &runningJob{id: jobID, action: action}
	s.mu.Unlock()

	job := repository.OSUpdateJob{
		ID:        jobID,
		AgentID:   agentID,
		Action:    action,
		Status:    "running",
		StartedAt: time.Now().Unix(),
	}
	if err := s.jobs.Create(ctx, job); err != nil {
		s.popRunning(agentID, jobID)
		return nil, err
	}

	raw, err := protocol.EncodeEnvelope(protocol.TypeCommand, time.Now().Unix(), protocol.CommandPayload{
		JobID:  jobID,
		Action: action,
	})
	if err != nil {
		s.popRunning(agentID, jobID)
		_ = s.jobs.FinishWithLogs(ctx, jobID, "error", err.Error(), "")
		return nil, err
	}

	sent, err := s.state.SendToAgent(agentID, raw)
	if !sent || err != nil {
		s.popRunning(agentID, jobID)
		msg := "agent non connecté"
		if err != nil {
			msg = err.Error()
		}
		_ = s.jobs.FinishWithLogs(ctx, jobID, "error", msg, "")
		return nil, errors.New(msg)
	}

	if action == protocol.ActionOSReboot {
		go func() {
			time.Sleep(10 * time.Second)
			s.popRunning(agentID, jobID)
		}()
	}

	return &job, nil
}

func (s *OSUpdateService) HandleCommandLog(_ context.Context, agentID string, p *protocol.CommandLogPayload) {
	if p == nil || p.JobID == "" {
		return
	}
	// Bufferise les logs en mémoire (cap 128 KiB) au lieu d'une écriture SQLite par ligne
	s.mu.Lock()
	if cur, ok := s.running[agentID]; ok && cur != nil && cur.id == p.JobID && cur.logs.Len() < 131072 {
		cur.logs.WriteString(p.Line)
		cur.logs.WriteByte('\n')
	}
	s.mu.Unlock()

	s.state.Broadcast("os_job_log", map[string]any{
		"agent_id": agentID,
		"job_id":   p.JobID,
		"line":     p.Line,
		"ts":       time.Now().Unix(),
	})
}

func (s *OSUpdateService) HandleCommandResult(ctx context.Context, agentID string, p *protocol.CommandResultPayload) {
	if p == nil || p.JobID == "" {
		return
	}
	logs := s.popRunning(agentID, p.JobID)
	status := p.Status
	if status != "ok" {
		status = "error"
	}
	_ = s.jobs.FinishWithLogs(ctx, p.JobID, status, p.Error, logs)
	if len(p.OSUpdates) > 0 {
		s.state.SetExtension(agentID, "os_updates", p.OSUpdates)
	}
	var parsedOS json.RawMessage
	if len(p.OSUpdates) > 0 {
		parsedOS = p.OSUpdates
	}
	s.state.Broadcast("os_job_result", map[string]any{
		"agent_id":    agentID,
		"job_id":      p.JobID,
		"status":      status,
		"error":       p.Error,
		"duration_ms": p.DurationMs,
		"os_updates":  parsedOS,
		"ts":          time.Now().Unix(),
	})
}

func (s *OSUpdateService) ListJobs(ctx context.Context, agentID string) ([]repository.OSUpdateJob, error) {
	return s.jobs.ListByAgent(ctx, agentID, 20)
}

func (s *OSUpdateService) OnAgentDisconnected(ctx context.Context, agentID string) {
	s.mu.Lock()
	cur, ok := s.running[agentID]
	if ok {
		delete(s.running, agentID)
	}
	s.mu.Unlock()
	if !ok || cur == nil || cur.id == "" {
		return
	}
	status := "error"
	errMsg := "agent déconnecté pendant l'opération"
	if cur.action == protocol.ActionOSReboot {
		status = "ok"
		errMsg = ""
	}
	_ = s.jobs.FinishWithLogs(ctx, cur.id, status, errMsg, cur.logs.String())
	s.state.Broadcast("os_job_result", map[string]any{
		"agent_id": agentID,
		"job_id":   cur.id,
		"status":   status,
		"error":    errMsg,
		"ts":       time.Now().Unix(),
	})
}

func (s *OSUpdateService) popRunning(agentID, jobID string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if cur, ok := s.running[agentID]; ok && cur != nil && cur.id == jobID {
		delete(s.running, agentID)
		return cur.logs.String()
	}
	return ""
}
