package service

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"moenito/hub/internal/domain"
)

// EventBus découple le moteur de monitoring des canaux de notification (Log/DB v1, Gotify/Webhooks v2).
type EventBus struct {
	mu        sync.RWMutex
	notifiers []domain.Notifier
	queue     chan domain.Event
	log       *slog.Logger
}

func NewEventBus(log *slog.Logger) *EventBus {
	return &EventBus{
		queue: make(chan domain.Event, 256),
		log:   log,
	}
}

func (b *EventBus) Register(n domain.Notifier) {
	if n == nil {
		return
	}
	b.mu.Lock()
	b.notifiers = append(b.notifiers, n)
	b.mu.Unlock()
}

func (b *EventBus) Publish(ev domain.Event) {
	if ev.Timestamp == 0 {
		ev.Timestamp = time.Now().Unix()
	}
	select {
	case b.queue <- ev:
	default:
		b.log.Warn("event bus queue full, dropping event", "type", ev.Type, "agent", ev.AgentID)
	}
}

func (b *EventBus) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			drainCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			for {
				select {
				case ev := <-b.queue:
					b.dispatch(drainCtx, ev)
				default:
					return
				}
			}
		case ev := <-b.queue:
			b.dispatch(ctx, ev)
		}
	}
}

func (b *EventBus) dispatch(ctx context.Context, ev domain.Event) {
	b.mu.RLock()
	list := append([]domain.Notifier(nil), b.notifiers...)
	b.mu.RUnlock()

	for _, n := range list {
		nCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		if err := n.Notify(nCtx, ev); err != nil {
			b.log.Warn("notifier failed", "notifier", n.Name(), "type", ev.Type, "error", err)
		}
		cancel()
	}
}
