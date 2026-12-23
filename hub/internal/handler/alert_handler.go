package handler

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"moenito/hub/internal/service"
)

type AlertHandler struct {
	alerts *service.AlertService
}

func NewAlertHandler(alerts *service.AlertService) *AlertHandler {
	return &AlertHandler{alerts: alerts}
}

func (h *AlertHandler) ListRules(w http.ResponseWriter, r *http.Request) {
	rules, err := h.alerts.ListRules(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Impossible de lister les règles")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"rules": rules})
}

func (h *AlertHandler) CreateRule(w http.ResponseWriter, r *http.Request) {
	var body struct {
		AgentID    *string `json:"agent_id"`
		Metric     string  `json:"metric"`
		Operator   string  `json:"operator"`
		Threshold  float64 `json:"threshold"`
		ForSeconds int     `json:"for_seconds"`
	}
	if err := decodeJSON(r, &body, 8<<10); err != nil {
		writeErr(w, http.StatusBadRequest, "Requête JSON invalide")
		return
	}
	if body.AgentID != nil && *body.AgentID == "" {
		body.AgentID = nil
	}
	ru, err := h.alerts.CreateRule(r.Context(), body.AgentID, body.Metric, body.Operator, body.Threshold, body.ForSeconds)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, ru)
}

func (h *AlertHandler) ToggleRule(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var body struct {
		Enabled bool `json:"enabled"`
	}
	if err := decodeJSON(r, &body, 4<<10); err != nil {
		writeErr(w, http.StatusBadRequest, "Requête JSON invalide")
		return
	}
	if err := h.alerts.ToggleRule(r.Context(), id, body.Enabled); err != nil {
		writeErr(w, http.StatusInternalServerError, "Mise à jour impossible")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *AlertHandler) DeleteRule(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := h.alerts.DeleteRule(r.Context(), id); err != nil {
		writeErr(w, http.StatusInternalServerError, "Suppression impossible")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *AlertHandler) ListEvents(w http.ResponseWriter, r *http.Request) {
	limit := 100
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 500 {
			limit = n
		}
	}
	events, err := h.alerts.ListEvents(r.Context(), limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Impossible de lire l'historique")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": events})
}
