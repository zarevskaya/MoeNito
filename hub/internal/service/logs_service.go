package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"moenito/hub/internal/hubstate"
	"moenito/hub/internal/repository"
	"moenito/shared/protocol"
)

const SourceHubConnections = "hub:connections"

var (
	ErrAgentNotFound = errors.New("serveur introuvable")
	ErrAgentOffline  = errors.New("ce serveur est hors ligne")
	ErrLogsTimeout   = errors.New("délai d'attente dépassé pour la lecture des logs")
)

type pendingLogReq struct {
	agentID string
	ch      chan *protocol.LogsResponsePayload
}

// LogsService orchestre les requêtes de logs à la demande entre le Hub et les Agents via WebSocket,
// et expose la source locale "hub:connections" (accessible même quand le serveur est hors ligne).
type LogsService struct {
	agents     *repository.AgentRepo
	connEvents *repository.ConnEventRepo
	state      *hubstate.Registry
	mu         sync.Mutex
	pending    map[string]pendingLogReq
}

func NewLogsService(agents *repository.AgentRepo, connEvents *repository.ConnEventRepo, state *hubstate.Registry) *LogsService {
	return &LogsService{
		agents:     agents,
		connEvents: connEvents,
		state:      state,
		pending:    make(map[string]pendingLogReq),
	}
}

func hubConnectionsSource() protocol.LogSource {
	return protocol.LogSource{
		ID:          SourceHubConnections,
		Name:        "Connexions & Déconnexions",
		Category:    "overview",
		Kind:        "hub",
		Path:        "moenito-hub (historique)",
		Description: "Historique des connexions, micro-coupures (< 30 s) et causes réelles de déconnexion",
	}
}

func (s *LogsService) ListSources(ctx context.Context, agentID string) (*protocol.LogsResponsePayload, error) {
	ag, err := s.agents.GetByID(ctx, agentID)
	if err != nil {
		return nil, fmt.Errorf("lecture serveur: %w", err)
	}
	if ag == nil {
		return nil, ErrAgentNotFound
	}

	hubSrc := hubConnectionsSource()

	// Si l'agent est hors ligne ou ne supporte pas encore la collecte de logs, on retourne quand même la source Hub.
	if !s.state.IsOnline(agentID) || !s.state.HasSender(agentID) {
		return &protocol.LogsResponsePayload{
			OK:          true,
			Sources:     []protocol.LogSource{hubSrc},
			CollectedAt: time.Now().Unix(),
		}, nil
	}

	resp, err := s.sendRequest(ctx, agentID, protocol.LogsRequestPayload{
		Action: "list",
	})
	if err != nil {
		// Repli gracieux : on conserve au moins l'historique des connexions côté Hub
		return &protocol.LogsResponsePayload{
			OK:          true,
			Sources:     []protocol.LogSource{hubSrc},
			CollectedAt: time.Now().Unix(),
		}, nil
	}

	// Insère la source Hub juste après "Erreurs & Alertes" (ou en premier si aucune)
	sources := make([]protocol.LogSource, 0, len(resp.Sources)+1)
	inserted := false
	for _, src := range resp.Sources {
		sources = append(sources, src)
		if !inserted && src.Category == "overview" {
			sources = append(sources, hubSrc)
			inserted = true
		}
	}
	if !inserted {
		sources = append([]protocol.LogSource{hubSrc}, sources...)
	}
	resp.Sources = sources
	return resp, nil
}

func (s *LogsService) ReadLogs(ctx context.Context, agentID, sourceID string, lines int, level, query string) (*protocol.LogsResponsePayload, error) {
	if sourceID == "" {
		return nil, errors.New("source de log requise")
	}
	if sourceID == SourceHubConnections {
		return s.readHubConnections(ctx, agentID, lines, level, query)
	}
	return s.sendRequest(ctx, agentID, protocol.LogsRequestPayload{
		Action:   "read",
		SourceID: sourceID,
		Lines:    lines,
		Level:    level,
		Query:    query,
	})
}

func (s *LogsService) readHubConnections(ctx context.Context, agentID string, lines int, level, query string) (*protocol.LogsResponsePayload, error) {
	ag, err := s.agents.GetByID(ctx, agentID)
	if err != nil {
		return nil, fmt.Errorf("lecture serveur: %w", err)
	}
	if ag == nil {
		return nil, ErrAgentNotFound
	}
	if lines <= 0 || lines > 1000 {
		lines = 300
	}
	var events []repository.ConnectionEvent
	if s.connEvents != nil {
		events, err = s.connEvents.ListByAgent(ctx, agentID, lines)
		if err != nil {
			return nil, fmt.Errorf("lecture historique connexions: %w", err)
		}
	}

	lvl := strings.ToLower(strings.TrimSpace(level))
	q := strings.ToLower(strings.TrimSpace(query))

	entries := make([]protocol.LogEntry, 0, len(events))
	for _, ev := range events {
		entryLvl := ev.Level
		if entryLvl == "" {
			entryLvl = "info"
		}
		if lvl != "" {
			switch lvl {
			case "error", "err":
				if entryLvl != "crit" && entryLvl != "err" {
					continue
				}
			case "warn", "warning":
				if entryLvl != "crit" && entryLvl != "err" && entryLvl != "warn" {
					continue
				}
			case "info":
				if entryLvl != "info" {
					continue
				}
			}
		}
		svc := "connexion"
		switch ev.EventType {
		case "micro_drop":
			svc = "micro-coupure"
		case "disconnected":
			svc = "déconnexion"
		}
		ts := time.Unix(ev.CreatedAt, 0).Format("2006-01-02 15:04:05")
		raw := ev.ReasonText
		if ev.RawError != "" {
			raw = fmt.Sprintf("[%s] %s | détail technique: %s", ev.ReasonCode, ev.ReasonText, ev.RawError)
		} else {
			raw = fmt.Sprintf("[%s] %s", ev.ReasonCode, ev.ReasonText)
		}
		if q != "" {
			if !strings.Contains(strings.ToLower(ev.ReasonText), q) &&
				!strings.Contains(strings.ToLower(ev.RawError), q) &&
				!strings.Contains(strings.ToLower(svc), q) &&
				!strings.Contains(strings.ToLower(ev.ReasonCode), q) {
				continue
			}
		}
		entries = append(entries, protocol.LogEntry{
			Timestamp: ts,
			Level:     entryLvl,
			Service:   svc,
			Message:   ev.ReasonText,
			Raw:       raw,
		})
	}

	return &protocol.LogsResponsePayload{
		OK:           true,
		SourceID:     SourceHubConnections,
		Entries:      entries,
		TotalMatched: len(entries),
		CollectedAt:  time.Now().Unix(),
	}, nil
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
