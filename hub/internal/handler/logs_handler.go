package handler

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"moenito/hub/internal/service"
)

type LogsHandler struct {
	svc *service.LogsService
}

func NewLogsHandler(svc *service.LogsService) *LogsHandler {
	return &LogsHandler{svc: svc}
}

func (h *LogsHandler) ListSources(w http.ResponseWriter, r *http.Request) {
	agentID := chi.URLParam(r, "id")
	resp, err := h.svc.ListSources(r.Context(), agentID)
	if err != nil {
		h.writeLogsErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"journal_enabled": resp.JournalEnabled,
		"sources":         resp.Sources,
		"collected_at":    resp.CollectedAt,
	})
}

func (h *LogsHandler) ReadLogs(w http.ResponseWriter, r *http.Request) {
	agentID := chi.URLParam(r, "id")
	q := r.URL.Query()
	sourceID := strings.TrimSpace(q.Get("source"))
	if sourceID == "" {
		writeErr(w, http.StatusBadRequest, "Paramètre source requis")
		return
	}
	lines := 300
	if raw := strings.TrimSpace(q.Get("lines")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			lines = n
		}
	}
	if lines > 1000 {
		lines = 1000
	}
	level := strings.TrimSpace(q.Get("level"))
	search := strings.TrimSpace(q.Get("q"))

	resp, err := h.svc.ReadLogs(r.Context(), agentID, sourceID, lines, level, search)
	if err != nil {
		h.writeLogsErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"source_id":       resp.SourceID,
		"journal_enabled": resp.JournalEnabled,
		"entries":         resp.Entries,
		"total_matched":   resp.TotalMatched,
		"truncated":       resp.Truncated,
		"collected_at":    resp.CollectedAt,
	})
}

func (h *LogsHandler) writeLogsErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, service.ErrAgentNotFound):
		writeErr(w, http.StatusNotFound, err.Error())
	case errors.Is(err, service.ErrAgentOffline):
		writeErr(w, http.StatusServiceUnavailable, err.Error())
	case errors.Is(err, service.ErrLogsTimeout):
		writeErr(w, http.StatusGatewayTimeout, err.Error())
	default:
		writeErr(w, http.StatusBadRequest, err.Error())
	}
}
