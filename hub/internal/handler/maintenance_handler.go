package handler

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"moenito/hub/internal/service"
)

type MaintenanceHandler struct {
	svc *service.MaintenanceService
}

func NewMaintenanceHandler(svc *service.MaintenanceService) *MaintenanceHandler {
	return &MaintenanceHandler{svc: svc}
}

func (h *MaintenanceHandler) List(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.List(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Impossible de lister les fenêtres de maintenance")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"windows": list})
}

func (h *MaintenanceHandler) Create(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name       string  `json:"name"`
		AgentID    *string `json:"agent_id"`
		TargetTag  string  `json:"target_tag"`
		DaysOfWeek string  `json:"days_of_week"`
		StartTime  string  `json:"start_time"`
		EndTime    string  `json:"end_time"`
		Timezone   string  `json:"timezone"`
	}
	if err := decodeJSON(r, &body, 8<<10); err != nil {
		writeErr(w, http.StatusBadRequest, "Requête JSON invalide")
		return
	}
	m, err := h.svc.Create(r.Context(), body.Name, body.AgentID, body.TargetTag, body.DaysOfWeek, body.StartTime, body.EndTime, body.Timezone)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, m)
}

func (h *MaintenanceHandler) Update(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var body struct {
		Name       string  `json:"name"`
		AgentID    *string `json:"agent_id"`
		TargetTag  string  `json:"target_tag"`
		DaysOfWeek string  `json:"days_of_week"`
		StartTime  string  `json:"start_time"`
		EndTime    string  `json:"end_time"`
		Timezone   string  `json:"timezone"`
		Enabled    *bool   `json:"enabled"`
	}
	if err := decodeJSON(r, &body, 8<<10); err != nil {
		writeErr(w, http.StatusBadRequest, "Requête JSON invalide")
		return
	}
	m, err := h.svc.Update(r.Context(), id, body.Name, body.AgentID, body.TargetTag, body.DaysOfWeek, body.StartTime, body.EndTime, body.Timezone, body.Enabled)
	if err != nil {
		status := http.StatusBadRequest
		if strings.Contains(err.Error(), "introuvable") {
			status = http.StatusNotFound
		}
		writeErr(w, status, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, m)
}

func (h *MaintenanceHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := h.svc.Delete(r.Context(), id); err != nil {
		writeErr(w, http.StatusInternalServerError, "Suppression impossible")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
