package handler

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"moenito/hub/internal/repository"
	"moenito/hub/internal/service"
)

type IntegrationHandler struct {
	tokens   *repository.APITokenRepo
	agents   *service.AgentService
	probes   *service.ProbeService
	alerts   *service.AlertService
	settings *repository.SettingsRepo
}

func NewIntegrationHandler(
	tokens *repository.APITokenRepo,
	agents *service.AgentService,
	probes *service.ProbeService,
	alerts *service.AlertService,
	settings *repository.SettingsRepo,
) *IntegrationHandler {
	return &IntegrationHandler{
		tokens:   tokens,
		agents:   agents,
		probes:   probes,
		alerts:   alerts,
		settings: settings,
	}
}

// --- API Tokens (admin session only) ---

func (h *IntegrationHandler) ListTokens(w http.ResponseWriter, r *http.Request) {
	list, err := h.tokens.List(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Impossible de lister les tokens API")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tokens": list})
}

func (h *IntegrationHandler) CreateToken(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name   string `json:"name"`
		Scopes string `json:"scopes"`
	}
	if err := decodeJSON(r, &body, 4<<10); err != nil {
		writeErr(w, http.StatusBadRequest, "Requête JSON invalide")
		return
	}
	tok, raw, err := h.tokens.Create(r.Context(), body.Name, body.Scopes)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"token":  raw,
		"record": tok,
	})
}

func (h *IntegrationHandler) DeleteToken(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := h.tokens.Delete(r.Context(), id); err != nil {
		writeErr(w, http.StatusInternalServerError, "Suppression impossible")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// --- Read-Only Summary API (for Homepage / Dashy / Widgets) ---

func (h *IntegrationHandler) ReadOnlySummary(w http.ResponseWriter, r *http.Request) {
	agents, err := h.agents.ListWithLatest(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Impossible de lire les serveurs")
		return
	}
	var online, offline int
	type roAgent struct {
		ID          string   `json:"id"`
		Name        string   `json:"name"`
		Status      string   `json:"status"`
		CPUPct      *float64 `json:"cpu_pct,omitempty"`
		MemPct      *float64 `json:"mem_pct,omitempty"`
		DiskUsedPct *float64 `json:"disk_used_pct,omitempty"`
		Uptime7d    *float64 `json:"uptime_7d,omitempty"`
		LastSeenAt  int64    `json:"last_seen_at"`
	}
	roAgents := make([]roAgent, 0, len(agents))
	for _, a := range agents {
		if a.Status == "online" {
			online++
		} else if a.Status == "offline" {
			offline++
		}
		item := roAgent{
			ID:         a.ID,
			Name:       a.Name,
			Status:     a.Status,
			Uptime7d:   a.Uptime7d,
			LastSeenAt: a.LastSeenAt,
		}
		if a.Latest != nil {
			cpu := a.Latest.CPUPct
			mem := a.Latest.MemPct
			dsk := a.Latest.DiskUsedPct
			item.CPUPct = &cpu
			item.MemPct = &mem
			item.DiskUsedPct = &dsk
		}
		roAgents = append(roAgents, item)
	}

	var probesUp, probesDown int
	type roProbe struct {
		ID            string   `json:"id"`
		Name          string   `json:"name"`
		Kind          string   `json:"kind"`
		Status        string   `json:"status"`
		LastLatencyMs int64    `json:"last_latency_ms"`
		Uptime24h     *float64 `json:"uptime_24h,omitempty"`
	}
	roProbes := []roProbe{}
	if h.probes != nil {
		if plist, err := h.probes.List(r.Context()); err == nil {
			for _, p := range plist {
				if !p.Enabled {
					continue
				}
				if p.LastStatus == "up" {
					probesUp++
				} else if p.LastStatus == "down" {
					probesDown++
				}
				roProbes = append(roProbes, roProbe{
					ID:            p.ID,
					Name:          p.Name,
					Kind:          p.Kind,
					Status:        p.LastStatus,
					LastLatencyMs: p.LastLatencyMs,
					Uptime24h:     p.Uptime24h,
				})
			}
		}
	}

	firing := 0
	if h.alerts != nil {
		if _, _, counts, err := h.alerts.ListEventsFiltered(r.Context(), repository.AlertEventFilter{Limit: 1}); err == nil {
			firing = counts.Firing
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"agents_total":   len(agents),
		"agents_online":  online,
		"agents_offline": offline,
		"probes_up":      probesUp,
		"probes_down":    probesDown,
		"alerts_firing":  firing,
		"agents":         roAgents,
		"probes":         roProbes,
		"generated_at":   time.Now().Unix(),
	})
}

// --- Prometheus /metrics exposition ---

func promEscape(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	s = strings.ReplaceAll(s, "\n", `\n`)
	return s
}

func (h *IntegrationHandler) PrometheusMetrics(w http.ResponseWriter, r *http.Request) {
	agents, err := h.agents.ListWithLatest(r.Context())
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	var b strings.Builder
	var online int
	for _, a := range agents {
		if a.Status == "online" {
			online++
		}
	}
	b.WriteString("# HELP moenito_agents_total Total configured agents\n")
	b.WriteString("# TYPE moenito_agents_total gauge\n")
	fmt.Fprintf(&b, "moenito_agents_total %d\n", len(agents))

	b.WriteString("# HELP moenito_agents_online Online agents count\n")
	b.WriteString("# TYPE moenito_agents_online gauge\n")
	fmt.Fprintf(&b, "moenito_agents_online %d\n", online)

	b.WriteString("# HELP moenito_agent_up Agent online status (1=online, 0=offline)\n")
	b.WriteString("# TYPE moenito_agent_up gauge\n")
	for _, a := range agents {
		up := 0
		if a.Status == "online" {
			up = 1
		}
		lbl := fmt.Sprintf(`agent_id="%s",agent_name="%s"`, promEscape(a.ID), promEscape(a.Name))
		fmt.Fprintf(&b, "moenito_agent_up{%s} %d\n", lbl, up)
	}

	b.WriteString("# HELP moenito_agent_cpu_percent Agent CPU utilization percent\n")
	b.WriteString("# TYPE moenito_agent_cpu_percent gauge\n")
	b.WriteString("# HELP moenito_agent_memory_percent Agent RAM utilization percent\n")
	b.WriteString("# TYPE moenito_agent_memory_percent gauge\n")
	b.WriteString("# HELP moenito_agent_disk_used_percent Agent max disk used percent\n")
	b.WriteString("# TYPE moenito_agent_disk_used_percent gauge\n")
	b.WriteString("# HELP moenito_agent_load1 Agent 1-minute load average\n")
	b.WriteString("# TYPE moenito_agent_load1 gauge\n")
	for _, a := range agents {
		if a.Latest == nil {
			continue
		}
		lbl := fmt.Sprintf(`agent_id="%s",agent_name="%s"`, promEscape(a.ID), promEscape(a.Name))
		fmt.Fprintf(&b, "moenito_agent_cpu_percent{%s} %.2f\n", lbl, a.Latest.CPUPct)
		fmt.Fprintf(&b, "moenito_agent_memory_percent{%s} %.2f\n", lbl, a.Latest.MemPct)
		fmt.Fprintf(&b, "moenito_agent_disk_used_percent{%s} %.2f\n", lbl, a.Latest.DiskUsedPct)
		fmt.Fprintf(&b, "moenito_agent_load1{%s} %.2f\n", lbl, a.Latest.Load1)
	}

	if h.probes != nil {
		if plist, err := h.probes.List(r.Context()); err == nil && len(plist) > 0 {
			b.WriteString("# HELP moenito_probe_up Probe status (1=up, 0=down)\n")
			b.WriteString("# TYPE moenito_probe_up gauge\n")
			b.WriteString("# HELP moenito_probe_latency_ms Probe last latency in milliseconds\n")
			b.WriteString("# TYPE moenito_probe_latency_ms gauge\n")
			for _, p := range plist {
				if !p.Enabled {
					continue
				}
				up := 0
				if p.LastStatus == "up" {
					up = 1
				}
				lbl := fmt.Sprintf(`probe_id="%s",probe_name="%s",kind="%s"`, promEscape(p.ID), promEscape(p.Name), promEscape(p.Kind))
				fmt.Fprintf(&b, "moenito_probe_up{%s} %d\n", lbl, up)
				fmt.Fprintf(&b, "moenito_probe_latency_ms{%s} %d\n", lbl, p.LastLatencyMs)
			}
		}
	}

	if h.alerts != nil {
		if _, _, counts, err := h.alerts.ListEventsFiltered(r.Context(), repository.AlertEventFilter{Limit: 1}); err == nil {
			b.WriteString("# HELP moenito_alerts_firing Active firing alerts count\n")
			b.WriteString("# TYPE moenito_alerts_firing gauge\n")
			fmt.Fprintf(&b, "moenito_alerts_firing %d\n", counts.Firing)
		}
	}

	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(b.String()))
}
