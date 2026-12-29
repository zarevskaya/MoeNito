package handler

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"moenito/hub/internal/repository"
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
		ProbeID    *string `json:"probe_id"`
		TargetTag  string  `json:"target_tag"`
		Metric     string  `json:"metric"`
		Operator   string  `json:"operator"`
		Threshold  float64 `json:"threshold"`
		ForSeconds int     `json:"for_seconds"`
		Severity   string  `json:"severity"`
	}
	if err := decodeJSON(r, &body, 8<<10); err != nil {
		writeErr(w, http.StatusBadRequest, "Requête JSON invalide")
		return
	}
	if body.AgentID != nil && *body.AgentID == "" {
		body.AgentID = nil
	}
	if body.ProbeID != nil && *body.ProbeID == "" {
		body.ProbeID = nil
	}
	ru, err := h.alerts.CreateRuleFull(r.Context(), body.AgentID, body.ProbeID, body.TargetTag, body.Metric, body.Operator, body.Threshold, body.ForSeconds, body.Severity)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, ru)
}

func (h *AlertHandler) UpdateRule(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var body struct {
		AgentID    *string `json:"agent_id"`
		ProbeID    *string `json:"probe_id"`
		TargetTag  string  `json:"target_tag"`
		Metric     string  `json:"metric"`
		Operator   string  `json:"operator"`
		Threshold  float64 `json:"threshold"`
		ForSeconds int     `json:"for_seconds"`
		Severity   string  `json:"severity"`
		Enabled    *bool   `json:"enabled"`
	}
	if err := decodeJSON(r, &body, 8<<10); err != nil {
		writeErr(w, http.StatusBadRequest, "Requête JSON invalide")
		return
	}
	if body.AgentID != nil && *body.AgentID == "" {
		body.AgentID = nil
	}
	if body.ProbeID != nil && *body.ProbeID == "" {
		body.ProbeID = nil
	}
	ru, err := h.alerts.UpdateRuleFull(r.Context(), id, body.AgentID, body.ProbeID, body.TargetTag, body.Metric, body.Operator, body.Threshold, body.ForSeconds, body.Severity, body.Enabled)
	if err != nil {
		status := http.StatusBadRequest
		if strings.Contains(err.Error(), "introuvable") {
			status = http.StatusNotFound
		}
		writeErr(w, status, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, ru)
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
	q := r.URL.Query()
	limit := 50
	if raw := q.Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 500 {
			limit = n
		}
	}
	offset := 0
	if raw := q.Get("offset"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= 0 {
			offset = n
		}
	}
	events, total, counts, err := h.alerts.ListEventsFiltered(r.Context(), repository.AlertEventFilter{
		State:   strings.TrimSpace(q.Get("state")),
		AgentID: strings.TrimSpace(q.Get("agent_id")),
		Metric:  strings.TrimSpace(q.Get("metric")),
		Query:   strings.TrimSpace(q.Get("q")),
		Limit:   limit,
		Offset:  offset,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Impossible de lire l'historique")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"events": events,
		"total":  total,
		"counts": counts,
	})
}

func (h *AlertHandler) ResolveEvent(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, http.StatusBadRequest, "Identifiant d'événement invalide")
		return
	}
	resolved, err := h.alerts.ResolveEvent(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Impossible de résoudre l'alerte")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "resolved": resolved})
}

func (h *AlertHandler) DeleteEvent(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, http.StatusBadRequest, "Identifiant d'événement invalide")
		return
	}
	deleted, err := h.alerts.DeleteEvent(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Suppression impossible")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "deleted": deleted})
}

func (h *AlertHandler) PurgeEvents(w http.ResponseWriter, r *http.Request) {
	scope := strings.TrimSpace(r.URL.Query().Get("scope"))
	if scope != "all" {
		scope = "resolved"
	}
	deleted, err := h.alerts.PurgeEvents(r.Context(), scope)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Purge impossible")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "deleted": deleted})
}
