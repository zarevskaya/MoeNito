package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"time"

	"moenito/hub/internal/hubstate"
	"moenito/hub/internal/repository"
	"moenito/shared/protocol"
)

var (
	ErrAgentNotFound = errors.New("serveur introuvable")
	ErrAgentOffline  = errors.New("ce serveur est hors ligne")
	ErrLogsTimeout   = errors.New("délai d'attente dépassé pour la lecture des logs")
)

type pendingLogReq struct {
	agentID string
	ch      chan *protocol.LogsResponsePayload
}

// LogsService orchestre les requêtes de logs à la demande entre le Hub et les Agents via WebSocket.
type LogsService struct {
	agents  *repository.AgentRepo
	state   *hubstate.Registry
	mu      sync.Mutex
	pending map[string]pendingLogReq
}

func NewLogsService(agents *repository.AgentRepo, state *hubstate.Registry) *LogsService {
	return &LogsService{
		agents:  agents,
		state:   state,
		pending: make(map[string]pendingLogReq),
	}
}

func (s *LogsService) ListSources(ctx context.Context, agentID string) (*protocol.LogsResponsePayload, error) {
	return s.sendRequest(ctx, agentID, protocol.LogsRequestPayload{
		Action: "list",
	})
}

func (s *LogsService) ReadLogs(ctx context.Context, agentID, sourceID string, lines int, level, query string) (*protocol.LogsResponsePayload, error) {
	if sourceID == "" {
		return nil, errors.New("source de log requise")
	}
	return s.sendRequest(ctx, agentID, protocol.LogsRequestPayload{
		Action:   "read",
		SourceID: sourceID,
		Lines:    lines,
		Level:    level,
		Query:    query,
	})
}

func (s *LogsService) HandleResponse(agentID string, resp *protocol.LogsResponsePayload) {
	if resp == nil || resp.RequestID == "" {
		return
	}
	s.mu.Lock()
	req, ok := s.pending[resp.RequestID]
	if ok && req.agentID == agentID {
		delete(s.pending, resp.RequestID)
	} else {
		ok = false
	}
	s.mu.Unlock()
	if ok {
		select {
		case req.ch <- resp:
		default:
		}
	}
}

func (s *LogsService) sendRequest(ctx context.Context, agentID string, payload protocol.LogsRequestPayload) (*protocol.LogsResponsePayload, error) {
	ag, err := s.agents.GetByID(ctx, agentID)
	if err != nil {
		return nil, fmt.Errorf("lecture serveur: %w", err)
	}
	if ag == nil {
		return nil, ErrAgentNotFound
	}
	if !s.state.IsOnline(agentID) {
		return nil, ErrAgentOffline
	}

	reqID := newLogRequestID()
	payload.RequestID = reqID
	raw, err := protocol.EncodeEnvelope(protocol.TypeLogsRequest, time.Now().Unix(), payload)
	if err != nil {
		return nil, err
	}

	ch := make(chan *protocol.LogsResponsePayload, 1)
	s.mu.Lock()
	s.pending[reqID] = pendingLogReq{agentID: agentID, ch: ch}
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.pending, reqID)
		s.mu.Unlock()
	}()

	sent, sendErr := s.state.SendToAgent(agentID, raw)
	if !sent {
		return nil, ErrAgentOffline
	}
	if sendErr != nil {
		return nil, fmt.Errorf("envoi requête logs à l'agent: %w", sendErr)
	}

	timer := time.NewTimer(12 * time.Second)
	defer timer.Stop()

	select {
	case resp := <-ch:
		if !resp.OK {
			if resp.Error != "" {
				return nil, errors.New(resp.Error)
			}
			return nil, errors.New("erreur lors de la lecture des logs sur l'agent")
		}
		return resp, nil
	case <-timer.C:
		return nil, ErrLogsTimeout
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func newLogRequestID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return "log_" + hex.EncodeToString(b)
}
