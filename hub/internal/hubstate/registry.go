package hubstate

import (
	"encoding/json"
	"sync"
	"time"

	"moenito/shared/model"
)

type LiveSnapshot struct {
	AgentID    string                     `json:"agent_id"`
	Status     string                     `json:"status"`
	TS         int64                      `json:"ts"`
	System     *model.SystemMetrics       `json:"system,omitempty"`
	Extensions map[string]json.RawMessage `json:"extensions,omitempty"`
	Containers int                        `json:"containers"`
}

type agentSender struct {
	connID string
	send   func([]byte) error
}

// Registry conserve le dernier état temps réel des agents et diffuse les mises à jour via SSE.
type Registry struct {
	mu         sync.RWMutex
	latest     map[string]*model.SystemMetrics
	extensions map[string]map[string]json.RawMessage
	containers map[string]int
	online     map[string]bool
	senders    map[string]agentSender
	subs       map[chan []byte]struct{}
	closed     bool
}

func NewRegistry() *Registry {
	return &Registry{
		latest:     make(map[string]*model.SystemMetrics),
		extensions: make(map[string]map[string]json.RawMessage),
		containers: make(map[string]int),
		online:     make(map[string]bool),
		senders:    make(map[string]agentSender),
		subs:       make(map[chan []byte]struct{}),
	}
}

func (r *Registry) RegisterSender(agentID, connID string, fn func([]byte) error) {
	r.mu.Lock()
	r.senders[agentID] = agentSender{connID: connID, send: fn}
	r.mu.Unlock()
}

// UnregisterSender supprime le sender uniquement s'il appartient encore à cette connexion.
// Retourne true si cette connexion était bien la connexion active de l'agent.
func (r *Registry) UnregisterSender(agentID, connID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	cur, ok := r.senders[agentID]
	if !ok || cur.connID != connID {
		return false
	}
	delete(r.senders, agentID)
	return true
}

func (r *Registry) SendToAgent(agentID string, raw []byte) (bool, error) {
	r.mu.RLock()
	cur, ok := r.senders[agentID]
	r.mu.RUnlock()
	if !ok || cur.send == nil {
		return false, nil
	}
	return true, cur.send(raw)
}

func (r *Registry) SetExtension(agentID, name string, raw json.RawMessage) {
	if len(raw) == 0 {
		return
	}
	r.mu.Lock()
	if r.extensions[agentID] == nil {
		r.extensions[agentID] = make(map[string]json.RawMessage)
	}
	r.extensions[agentID][name] = raw
	extsCopy := make(map[string]json.RawMessage, len(r.extensions[agentID]))
	for k, v := range r.extensions[agentID] {
		extsCopy[k] = v
	}
	sys := r.latest[agentID]
	status := "offline"
	if r.online[agentID] {
		status = "online"
	}
	cnt := r.containers[agentID]
	r.mu.Unlock()

	r.Broadcast("metrics", LiveSnapshot{
		AgentID:    agentID,
		Status:     status,
		TS:         time.Now().Unix(),
		System:     sys,
		Extensions: extsCopy,
		Containers: cnt,
	})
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

func (r *Registry) HasSender(agentID string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	cur, ok := r.senders[agentID]
	return ok && cur.send != nil
}

func (r *Registry) UpdateLatest(agentID string, ts int64, sys model.SystemMetrics, exts map[string]json.RawMessage, containersCount int) {
	cp := sys
	r.mu.Lock()
	r.latest[agentID] = &cp
	r.containers[agentID] = containersCount
	if len(exts) > 0 {
		if r.extensions[agentID] == nil {
			r.extensions[agentID] = make(map[string]json.RawMessage, len(exts))
		}
		for k, v := range exts {
			r.extensions[agentID][k] = v
		}
	}
	var extsCopy map[string]json.RawMessage
	if cur := r.extensions[agentID]; len(cur) > 0 {
		extsCopy = make(map[string]json.RawMessage, len(cur))
		for k, v := range cur {
			extsCopy[k] = v
		}
	}
	r.online[agentID] = true
	r.mu.Unlock()

	r.Broadcast("metrics", LiveSnapshot{
		AgentID:    agentID,
		Status:     "online",
		TS:         ts,
		System:     &cp,
		Extensions: extsCopy,
		Containers: containersCount,
	})
}

func (r *Registry) GetLatest(agentID string) *model.SystemMetrics {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.latest[agentID]
}

func (r *Registry) GetExtensions(agentID string) map[string]json.RawMessage {
	r.mu.RLock()
	defer r.mu.RUnlock()
	src := r.extensions[agentID]
	if len(src) == 0 {
		return nil
	}
	cp := make(map[string]json.RawMessage, len(src))
	for k, v := range src {
		cp[k] = v
	}
	return cp
}

func (r *Registry) Remove(agentID string) {
	r.mu.Lock()
	delete(r.latest, agentID)
	delete(r.extensions, agentID)
	delete(r.containers, agentID)
	delete(r.online, agentID)
	delete(r.senders, agentID)
	r.mu.Unlock()
}

func (r *Registry) Subscribe() chan []byte {
	ch := make(chan []byte, 32)
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		close(ch)
		return ch
	}
	r.subs[ch] = struct{}{}
	r.mu.Unlock()
	return ch
}

func (r *Registry) Unsubscribe(ch chan []byte) {
	r.mu.Lock()
	_, ok := r.subs[ch]
	if ok {
		delete(r.subs, ch)
	}
	r.mu.Unlock()
	if ok {
		close(ch)
	}
}

// Close ferme tous les abonnés SSE actifs pour débloquer http.Server.Shutdown immédiatement.
func (r *Registry) Close() {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return
	}
	r.closed = true
	subs := r.subs
	r.subs = make(map[chan []byte]struct{})
	r.mu.Unlock()
	for ch := range subs {
		close(ch)
	}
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
