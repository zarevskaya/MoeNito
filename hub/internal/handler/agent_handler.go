package handler

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"moenito/hub/internal/config"
	"moenito/hub/internal/domain"
	"moenito/hub/internal/service"
)

type AgentHandler struct {
	agents  *service.AgentService
	cfg     *config.Config
	version string
}

func NewAgentHandler(agents *service.AgentService, cfg *config.Config, version string) *AgentHandler {
	return &AgentHandler{agents: agents, cfg: cfg, version: version}
}

func (h *AgentHandler) List(w http.ResponseWriter, r *http.Request) {
	list, err := h.agents.ListWithLatest(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Impossible de lister les serveurs")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"agents": list})
}

func (h *AgentHandler) Create(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &body, 8<<10); err != nil {
		writeErr(w, http.StatusBadRequest, "Requête JSON invalide")
		return
	}
	wsURL := h.inferHubWSURL(r)
	created, err := h.agents.Create(r.Context(), body.Name, wsURL, h.version)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (h *AgentHandler) Get(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	ag, err := h.agents.Get(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Erreur interne")
		return
	}
	if ag == nil {
		writeErr(w, http.StatusNotFound, "Serveur introuvable")
		return
	}
	writeJSON(w, http.StatusOK, ag)
}

func (h *AgentHandler) Rename(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var body struct {
		Name            *string                 `json:"name"`
		Notes           *string                 `json:"notes"`
		Tags            *[]string               `json:"tags"`
		AlertExclusions *domain.AlertExclusions `json:"alert_exclusions"`
	}
	if err := decodeJSON(r, &body, 16<<10); err != nil {
		writeErr(w, http.StatusBadRequest, "Requête JSON invalide")
		return
	}
	if body.Name == nil && body.Notes == nil && body.Tags == nil && body.AlertExclusions == nil {
		writeErr(w, http.StatusBadRequest, "Aucun champ à mettre à jour")
		return
	}
	if err := h.agents.UpdateProfile(r.Context(), id, body.Name, body.Notes, body.Tags, body.AlertExclusions); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *AgentHandler) SetMaintenance(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var body struct {
		DurationMinutes int   `json:"duration_minutes"`
		Until           int64 `json:"until"`
	}
	if err := decodeJSON(r, &body, 4<<10); err != nil {
		writeErr(w, http.StatusBadRequest, "Requête JSON invalide")
		return
	}
	until, err := h.agents.SetMaintenance(r.Context(), id, body.DurationMinutes, body.Until)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Impossible de modifier le mode maintenance")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "maintenance_until": until})
}

func (h *AgentHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := h.agents.Delete(r.Context(), id); err != nil {
		writeErr(w, http.StatusInternalServerError, "Suppression impossible")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *AgentHandler) Metrics(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	rng := r.URL.Query().Get("range")
	if rng == "" {
		rng = "1h"
	}
	pts, err := h.agents.QueryMetrics(r.Context(), id, rng)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Impossible de lire les métriques")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"range": rng, "points": pts})
}

func (h *AgentHandler) Containers(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	list, err := h.agents.ListContainers(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Impossible de lire les conteneurs")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"containers": list})
}

func (h *AgentHandler) inferHubWSURL(r *http.Request) string {
	if h.cfg.HubPublicURL != "" {
		u := strings.TrimRight(h.cfg.HubPublicURL, "/")
		u = strings.Replace(u, "https://", "wss://", 1)
		u = strings.Replace(u, "http://", "ws://", 1)
		return u + "/ws/agent"
	}
	scheme := "ws"
	if isHTTPS(r, h.cfg) {
		scheme = "wss"
	}
	return scheme + "://" + r.Host + "/ws/agent"
}
