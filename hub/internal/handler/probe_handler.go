package handler

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"moenito/hub/internal/service"
)

type ProbeHandler struct {
	probes *service.ProbeService
}

func NewProbeHandler(probes *service.ProbeService) *ProbeHandler {
	return &ProbeHandler{probes: probes}
}

func (h *ProbeHandler) List(w http.ResponseWriter, r *http.Request) {
	list, err := h.probes.List(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Impossible de lister les sondes")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"probes": list})
}

func (h *ProbeHandler) Create(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name           string `json:"name"`
		URL            string `json:"url"`
		IntervalSec    int    `json:"interval_sec"`
		TimeoutSec     int    `json:"timeout_sec"`
		ExpectedStatus int    `json:"expected_status"`
		TLSWarnDays    int    `json:"tls_warn_days"`
	}
	if err := decodeJSON(r, &body, 8<<10); err != nil {
		writeErr(w, http.StatusBadRequest, "Requête JSON invalide")
		return
	}
	p, err := h.probes.Create(r.Context(), body.Name, body.URL, body.IntervalSec, body.TimeoutSec, body.ExpectedStatus, body.TLSWarnDays)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (h *ProbeHandler) Update(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var body struct {
		Name           string `json:"name"`
		URL            string `json:"url"`
		IntervalSec    int    `json:"interval_sec"`
		TimeoutSec     int    `json:"timeout_sec"`
		ExpectedStatus int    `json:"expected_status"`
		TLSWarnDays    int    `json:"tls_warn_days"`
		Enabled        *bool  `json:"enabled"`
	}
	if err := decodeJSON(r, &body, 8<<10); err != nil {
		writeErr(w, http.StatusBadRequest, "Requête JSON invalide")
		return
	}
	p, err := h.probes.Update(r.Context(), id, body.Name, body.URL, body.IntervalSec, body.TimeoutSec, body.ExpectedStatus, body.TLSWarnDays, body.Enabled)
	if err != nil {
		status := http.StatusBadRequest
		if strings.Contains(err.Error(), "introuvable") {
			status = http.StatusNotFound
		}
		writeErr(w, status, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (h *ProbeHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := h.probes.Delete(r.Context(), id); err != nil {
		writeErr(w, http.StatusInternalServerError, "Suppression impossible")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *ProbeHandler) CheckNow(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	p, err := h.probes.CheckNow(r.Context(), id)
	if err != nil {
		status := http.StatusInternalServerError
		if strings.Contains(err.Error(), "introuvable") {
			status = http.StatusNotFound
		}
		writeErr(w, status, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, p)
}
