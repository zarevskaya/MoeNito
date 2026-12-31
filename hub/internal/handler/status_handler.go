package handler

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"moenito/hub/internal/repository"
	"moenito/hub/internal/service"
)

type StatusPageConfig struct {
	Enabled     bool     `json:"enabled"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	AgentIDs    []string `json:"agent_ids"`
	ProbeIDs    []string `json:"probe_ids"`
}

type StatusPageHandler struct {
	settings *repository.SettingsRepo
	agents   *service.AgentService
	probes   *service.ProbeService
}

func NewStatusPageHandler(settings *repository.SettingsRepo, agents *service.AgentService, probes *service.ProbeService) *StatusPageHandler {
	return &StatusPageHandler{settings: settings, agents: agents, probes: probes}
}

func (h *StatusPageHandler) loadConfig(r *http.Request) StatusPageConfig {
	all, _ := h.settings.GetAll(r.Context())
	cfg := StatusPageConfig{
		AgentIDs: []string{},
		ProbeIDs: []string{},
	}
	if raw, ok := all["status_page_enabled"]; ok {
		var b bool
		if err := json.Unmarshal(raw, &b); err == nil {
			cfg.Enabled = b
		} else {
			var s string
			_ = json.Unmarshal(raw, &s)
			cfg.Enabled = s == "true"
		}
	}
	if raw, ok := all["status_page_title"]; ok {
		_ = json.Unmarshal(raw, &cfg.Title)
	}
	if raw, ok := all["status_page_description"]; ok {
		_ = json.Unmarshal(raw, &cfg.Description)
	}
	if cfg.Title == "" {
		var inst string
		if raw, ok := all["instance_name"]; ok {
			_ = json.Unmarshal(raw, &inst)
		}
		if inst != "" {
			cfg.Title = inst + " — Statut"
		} else {
			cfg.Title = "Statut des services"
		}
	}
	if raw, ok := all["status_page_agent_ids"]; ok {
		_ = json.Unmarshal(raw, &cfg.AgentIDs)
	}
	if raw, ok := all["status_page_probe_ids"]; ok {
		_ = json.Unmarshal(raw, &cfg.ProbeIDs)
	}
	if cfg.AgentIDs == nil {
		cfg.AgentIDs = []string{}
	}
	if cfg.ProbeIDs == nil {
		cfg.ProbeIDs = []string{}
	}
	return cfg
}

func (h *StatusPageHandler) GetConfig(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.loadConfig(r))
}

func (h *StatusPageHandler) UpdateConfig(w http.ResponseWriter, r *http.Request) {
	var body StatusPageConfig
	if err := decodeJSON(r, &body, 16<<10); err != nil {
		writeErr(w, http.StatusBadRequest, "Requête JSON invalide")
		return
	}
	title := strings.TrimSpace(body.Title)
	if len(title) > 80 {
		title = title[:80]
	}
	desc := strings.TrimSpace(body.Description)
	if len(desc) > 240 {
		desc = desc[:240]
	}
	if body.AgentIDs == nil {
		body.AgentIDs = []string{}
	}
	if body.ProbeIDs == nil {
		body.ProbeIDs = []string{}
	}
	ctx := r.Context()
	now := time.Now().Unix()
	_ = h.settings.Set(ctx, "status_page_enabled", body.Enabled, now)
	_ = h.settings.Set(ctx, "status_page_title", title, now)
	_ = h.settings.Set(ctx, "status_page_description", desc, now)
	_ = h.settings.Set(ctx, "status_page_agent_ids", body.AgentIDs, now)
	_ = h.settings.Set(ctx, "status_page_probe_ids", body.ProbeIDs, now)

	writeJSON(w, http.StatusOK, h.loadConfig(r))
}

// PublicStatus expose UNIQUEMENT les éléments explicitement sélectionnés, sans aucune donnée sensible (IP, URL, OS, erreurs brutes).
func (h *StatusPageHandler) PublicStatus(w http.ResponseWriter, r *http.Request) {
	cfg := h.loadConfig(r)
	if !cfg.Enabled {
		writeErr(w, http.StatusNotFound, "Page de statut désactivée")
		return
	}

	agAllow := make(map[string]bool, len(cfg.AgentIDs))
	for _, id := range cfg.AgentIDs {
		agAllow[id] = true
	}
	prAllow := make(map[string]bool, len(cfg.ProbeIDs))
	for _, id := range cfg.ProbeIDs {
		prAllow[id] = true
	}

	type pubAgent struct {
		ID         string   `json:"id"`
		Name       string   `json:"name"`
		Status     string   `json:"status"`
		Uptime7d   *float64 `json:"uptime_7d,omitempty"`
		Uptime30d  *float64 `json:"uptime_30d,omitempty"`
		LastSeenAt int64    `json:"last_seen_at"`
	}
	pubAgents := []pubAgent{}
	degraded := false

	if len(agAllow) > 0 && h.agents != nil {
		if list, err := h.agents.ListWithLatest(r.Context()); err == nil {
			for _, a := range list {
				if !agAllow[a.ID] {
					continue
				}
				if a.Status != "online" {
					degraded = true
				}
				pubAgents = append(pubAgents, pubAgent{
					ID:         a.ID,
					Name:       a.Name,
					Status:     a.Status,
					Uptime7d:   a.Uptime7d,
					Uptime30d:  a.Uptime30d,
					LastSeenAt: a.LastSeenAt,
				})
			}
		}
	}

	type pubCheck struct {
		Up        bool  `json:"up"`
		LatencyMs int64 `json:"latency_ms"`
		CheckedAt int64 `json:"checked_at"`
	}
	type pubProbe struct {
		ID            string     `json:"id"`
		Name          string     `json:"name"`
		Kind          string     `json:"kind"`
		Status        string     `json:"status"`
		LastLatencyMs int64      `json:"last_latency_ms"`
		Uptime24h     *float64   `json:"uptime_24h,omitempty"`
		LastCheckedAt int64      `json:"last_checked_at"`
		RecentChecks  []pubCheck `json:"recent_checks,omitempty"`
	}
	pubProbes := []pubProbe{}
	if len(prAllow) > 0 && h.probes != nil {
		if list, err := h.probes.List(r.Context()); err == nil {
			for _, p := range list {
				if !prAllow[p.ID] || !p.Enabled {
					continue
				}
				if p.LastStatus == "down" {
					degraded = true
				}
				checks := make([]pubCheck, 0, len(p.RecentChecks))
				for _, c := range p.RecentChecks {
					checks = append(checks, pubCheck{Up: c.Up, LatencyMs: c.LatencyMs, CheckedAt: c.CheckedAt})
				}
				pubProbes = append(pubProbes, pubProbe{
					ID:            p.ID,
					Name:          p.Name,
					Kind:          p.Kind,
					Status:        p.LastStatus,
					LastLatencyMs: p.LastLatencyMs,
					Uptime24h:     p.Uptime24h,
					LastCheckedAt: p.LastCheckedAt,
					RecentChecks:  checks,
				})
			}
		}
	}

	overall := "operational"
	if degraded {
		overall = "degraded"
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"title":        cfg.Title,
		"description":  cfg.Description,
		"overall":      overall,
		"agents":       pubAgents,
		"probes":       pubProbes,
		"generated_at": time.Now().Unix(),
	})
}
