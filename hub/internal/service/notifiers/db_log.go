package notifiers

import (
	"context"
	"log/slog"

	"moenito/hub/internal/domain"
)

// LogNotifier est l'implémentation v1 de domain.Notifier : journalisation structurée des événements.
// Gotify / ntfy / Webhooks s'ajouteront dans ce package en implémentant la même interface.
type LogNotifier struct {
	log *slog.Logger
}

func NewLogNotifier(log *slog.Logger) *LogNotifier {
	return &LogNotifier{log: log}
}

func (n *LogNotifier) Name() string { return "log" }

func (n *LogNotifier) Notify(_ context.Context, ev domain.Event) error {
	n.log.Info("moenito event",
		"type", ev.Type,
		"severity", ev.Severity,
		"agent", ev.AgentName,
		"title", ev.Title,
		"message", ev.Message,
	)
	return nil
}
