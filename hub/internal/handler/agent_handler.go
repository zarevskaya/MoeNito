package handler

import (
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"moenito/hub/internal/config"
	"moenito/hub/internal/repository"
	"moenito/hub/internal/service"
)

type AgentHandler struct {
	agents  *service.AgentService
	metrics *repository.MetricsRepo
	cfg     *config.Config
	version string
}

func NewAgentHandler(agents *service.AgentService, metrics *repository.MetricsRepo, cfg *config.Config, version string) *AgentHandler {
	return &AgentHandler{agents: agents, metrics: metrics, cfg: cfg, version: version}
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
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &body, 8<<10); err != nil {
		writeErr(w, http.StatusBadRequest, "Requête JSON invalide")
		return
	}
	if err := h.agents.Rename(r.Context(), id, body.Name); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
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
	pts, err := h.metrics.QuerySeries(r.Context(), id, rng, time.Now().Unix())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Impossible de lire les métriques")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"range": rng, "points": pts})
}

func (h *AgentHandler) Containers(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	list, err := h.metrics.ListContainers(r.Context(), id)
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
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "wss"
	}
	return scheme + "://" + r.Host + "/ws/agent"
}
