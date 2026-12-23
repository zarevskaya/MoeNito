package handler

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"moenito/hub/internal/config"
	"moenito/hub/internal/domain"
	"moenito/hub/internal/hubstate"
	"moenito/hub/internal/repository"
)

type SettingsHandler struct {
	repo  *repository.SettingsRepo
	state *hubstate.Registry
	cfg   *config.Config
}

func NewSettingsHandler(repo *repository.SettingsRepo, state *hubstate.Registry, cfg *config.Config) *SettingsHandler {
	return &SettingsHandler{repo: repo, state: state, cfg: cfg}
}

func (h *SettingsHandler) Get(w http.ResponseWriter, r *http.Request) {
	all, err := h.repo.GetAll(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Impossible de lire les réglages")
		return
	}
	channels, err := h.repo.ListChannels(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Impossible de lire les canaux")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"settings": all,
		"channels": channels,
		"retention": map[string]any{
			"raw_hours": int(h.cfg.RetentionRaw.Hours()),
			"5m_days":   int(h.cfg.Retention5m.Hours() / 24),
			"1h_days":   int(h.cfg.Retention1h.Hours() / 24),
		},
	})
}

func (h *SettingsHandler) Update(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := decodeJSON(r, &body, 32<<10); err != nil {
		writeErr(w, http.StatusBadRequest, "Requête JSON invalide")
		return
	}
	now := time.Now().Unix()
	allowed := map[string]bool{"theme": true, "instance_name": true}
	for k, v := range body {
		if !allowed[k] {
			continue
		}
		if err := h.repo.Set(r.Context(), k, v, now); err != nil {
			writeErr(w, http.StatusInternalServerError, "Enregistrement impossible")
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *SettingsHandler) SaveChannel(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID      string   `json:"id"`
		Kind    string   `json:"kind"`
		Name    string   `json:"name"`
		Enabled bool     `json:"enabled"`
		Config  string   `json:"config_json"`
		Events  []string `json:"events"`
	}
	if err := decodeJSON(r, &body, 16<<10); err != nil {
		writeErr(w, http.StatusBadRequest, "Requête JSON invalide")
		return
	}
	switch body.Kind {
	case "log", "gotify", "ntfy", "webhook":
	default:
		writeErr(w, http.StatusBadRequest, "Type de canal non supporté")
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" || len(name) > 64 {
		writeErr(w, http.StatusBadRequest, "Nom du canal invalide")
		return
	}
	id := body.ID
	if id == "" {
		b := make([]byte, 8)
		_, _ = rand.Read(b)
		id = hex.EncodeToString(b)
	}
	if body.Config == "" {
		body.Config = "{}"
	}
	if len(body.Events) == 0 {
		body.Events = []string{"firing", "resolved", "offline"}
	}
	now := time.Now().Unix()
	ch := domain.NotificationChannel{
		ID:        id,
		Kind:      body.Kind,
		Name:      name,
		Enabled:   body.Enabled,
		Config:    body.Config,
		Events:    body.Events,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := h.repo.SaveChannel(r.Context(), ch, ""); err != nil {
		writeErr(w, http.StatusInternalServerError, "Enregistrement impossible")
		return
	}
	writeJSON(w, http.StatusOK, ch)
}

func (h *SettingsHandler) DeleteChannel(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := h.repo.DeleteChannel(r.Context(), id); err != nil {
		writeErr(w, http.StatusInternalServerError, "Suppression impossible")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// StreamSSE diffuse les métriques et changements de statut en temps réel au frontend.
func (h *SettingsHandler) StreamSSE(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, http.StatusInternalServerError, "SSE non supporté")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(": connected\n\n"))
	flusher.Flush()

	ch := h.state.Subscribe()
	defer h.state.Unsubscribe(ch)

	ping := time.NewTicker(25 * time.Second)
	defer ping.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case frame, ok := <-ch:
			if !ok {
				return
			}
			if _, err := w.Write(frame); err != nil {
				return
			}
			flusher.Flush()
		case <-ping.C:
			if _, err := w.Write([]byte(": ping\n\n")); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}
