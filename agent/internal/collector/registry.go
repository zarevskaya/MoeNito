package collector

import (
	"context"
	"encoding/json"
)

// ExtensionCollector permet d'ajouter de nouvelles collectes (SMART, températures, backups...)
// sans modifier le protocole de base ni le cœur de l'agent.
type ExtensionCollector interface {
	Name() string
	Collect(ctx context.Context) (json.RawMessage, error)
}

type Registry struct {
	collectors []ExtensionCollector
}

func NewRegistry() *Registry {
	return &Registry{}
}

func (r *Registry) Register(c ExtensionCollector) {
	if c != nil {
		r.collectors = append(r.collectors, c)
	}
}

func (r *Registry) Capabilities() []string {
	out := make([]string, 0, len(r.collectors))
	for _, c := range r.collectors {
		out = append(out, c.Name())
	}
	return out
}

func (r *Registry) CollectAll(ctx context.Context) map[string]json.RawMessage {
	if len(r.collectors) == 0 {
		return nil
	}
	out := make(map[string]json.RawMessage, len(r.collectors))
	for _, c := range r.collectors {
		raw, err := c.Collect(ctx)
		if err == nil && len(raw) > 0 {
			out[c.Name()] = raw
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
