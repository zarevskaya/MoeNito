package hubstate

import (
	"encoding/json"
	"sync"

	"moenito/shared/model"
)

type LiveSnapshot struct {
	AgentID    string               `json:"agent_id"`
	Status     string               `json:"status"`
	TS         int64                `json:"ts"`
	System     *model.SystemMetrics `json:"system,omitempty"`
	Containers int                  `json:"containers"`
}

// Registry conserve le dernier état temps réel des agents et diffuse les mises à jour via SSE.
type Registry struct {
	mu      sync.RWMutex
	latest  map[string]*model.SystemMetrics
	online  map[string]bool
	subs    map[chan []byte]struct{}
}

func NewRegistry() *Registry {
	return &Registry{
		latest: make(map[string]*model.SystemMetrics),
		online: make(map[string]bool),
		subs:   make(map[chan []byte]struct{}),
	}
}

func (r *Registry) SetOnline(agentID string, on bool) {
	r.mu.Lock()
	r.online[agentID] = on
	r.mu.Unlock()
}

func (r *Registry) IsOnline(agentID string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.online[agentID]
}

func (r *Registry) UpdateLatest(agentID string, ts int64, sys model.SystemMetrics, containersCount int) {
	cp := sys
	r.mu.Lock()
	r.latest[agentID] = &cp
	r.online[agentID] = true
	r.mu.Unlock()

	r.Broadcast("metrics", LiveSnapshot{
		AgentID:    agentID,
		Status:     "online",
		TS:         ts,
		System:     &cp,
		Containers: containersCount,
	})
}

func (r *Registry) GetLatest(agentID string) *model.SystemMetrics {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.latest[agentID]
}

func (r *Registry) Remove(agentID string) {
	r.mu.Lock()
	delete(r.latest, agentID)
	delete(r.online, agentID)
	r.mu.Unlock()
}

func (r *Registry) Subscribe() chan []byte {
	ch := make(chan []byte, 32)
	r.mu.Lock()
	r.subs[ch] = struct{}{}
	r.mu.Unlock()
	return ch
}

func (r *Registry) Unsubscribe(ch chan []byte) {
	r.mu.Lock()
	delete(r.subs, ch)
	r.mu.Unlock()
	close(ch)
}

func (r *Registry) Broadcast(eventName string, data any) {
	raw, err := json.Marshal(data)
	if err != nil {
		return
	}
	frame := []byte("event: " + eventName + "\ndata: " + string(raw) + "\n\n")
	r.mu.RLock()
	for ch := range r.subs {
		select {
		case ch <- frame:
		default:
			// client lent : on saute cette frame sans bloquer l'ingestion
		}
	}
	r.mu.RUnlock()
}
