package domain

import "context"

// Notifier est l'interface découplée pour brancher Gotify, ntfy, Webhooks ou e-mail
// sur le bus d'événements interne sans modifier le moteur de monitoring.
type Notifier interface {
	Name() string
	Notify(ctx context.Context, ev Event) error
}
