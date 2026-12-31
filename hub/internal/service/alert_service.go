package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"moenito/hub/internal/domain"
	"moenito/hub/internal/repository"
	"moenito/shared/model"
)

type AlertService struct {
	repo        *repository.AlertRepo
	agents      *repository.AgentRepo
	probes      *repository.ProbeRepo
	maintenance *MaintenanceService
	bus         *EventBus

	mu          sync.Mutex
	breachSince map[string]int64 // "ruleID:agentID" ou "probe:ruleID:probeID" -> unix ts
	rulesCache  []domain.AlertRule
	rulesLoaded bool
}

func NewAlertService(repo *repository.AlertRepo, agents *repository.AgentRepo, bus *EventBus) *AlertService {
	return &AlertService{
		repo:        repo,
		agents:      agents,
		bus:         bus,
		breachSince: make(map[string]int64),
	}
}

func (s *AlertService) SetProbes(probes *repository.ProbeRepo) {
	s.probes = probes
}

func (s *AlertService) SetMaintenance(m *MaintenanceService) {
	s.maintenance = m
}

func isProbeMetric(metric string) bool {
	switch metric {
	case "probe_down", "probe_latency_ms", "probe_tls_expiry":
		return true
	default:
		return false
	}
}

func validateRuleParams(metric, operator string, forSec int) (string, int, error) {
	switch metric {
	case "cpu_pct", "mem_pct", "disk_used_pct", "load_1", "offline",
		"temp_max", "docker_unhealthy", "os_security_updates", "os_reboot_required", "fail2ban_down",
		"smart_failed", "service_down",
		"probe_down", "probe_latency_ms", "probe_tls_expiry":
	default:
		return "", 0, errors.New("métrique d'alerte non supportée")
	}
	switch operator {
	case "gt", "gte", "lt", "lte":
	default:
		operator = "gt"
	}
	if forSec < 0 || forSec > 86400 {
		forSec = 120
	}
	return operator, forSec, nil
}

func normalizeSeverity(sev string) string {
	switch strings.ToLower(strings.TrimSpace(sev)) {
	case "warning", "critical":
		return strings.ToLower(strings.TrimSpace(sev))
	default:
		return "auto"
	}
}

func (s *AlertService) CreateRule(ctx context.Context, agentID *string, metric, operator string, threshold float64, forSec int) (*domain.AlertRule, error) {
	return s.CreateRuleWithOptions(ctx, agentID, "", metric, operator, threshold, forSec, "auto")
}

func (s *AlertService) CreateRuleWithOptions(ctx context.Context, agentID *string, targetTag, metric, operator string, threshold float64, forSec int, severity string) (*domain.AlertRule, error) {
	return s.CreateRuleFull(ctx, agentID, nil, targetTag, metric, operator, threshold, forSec, severity)
}

func (s *AlertService) CreateRuleFull(ctx context.Context, agentID, probeID *string, targetTag, metric, operator string, threshold float64, forSec int, severity string) (*domain.AlertRule, error) {
	operator, forSec, err := validateRuleParams(metric, operator, forSec)
	if err != nil {
		return nil, err
	}
	targetTag = strings.TrimSpace(targetTag)
	if isProbeMetric(metric) {
		agentID = nil
		targetTag = ""
		if probeID != nil {
			trimmed := strings.TrimSpace(*probeID)
			if trimmed == "" {
				probeID = nil
			} else {
				probeID = &trimmed
				if s.probes != nil {
					p, err := s.probes.GetByID(ctx, trimmed)
					if err != nil {
						return nil, err
					}
					if p == nil {
						return nil, errors.New("sonde introuvable")
					}
				}
			}
		}
	} else {
		probeID = nil
		if agentID != nil && *agentID != "" {
			targetTag = ""
		}
	}
	idBytes := make([]byte, 8)
	_, _ = rand.Read(idBytes)
	now := time.Now().Unix()
	ru := domain.AlertRule{
		ID:         hex.EncodeToString(idBytes),
		AgentID:    agentID,
		ProbeID:    probeID,
		TargetTag:  targetTag,
		Metric:     metric,
		Operator:   operator,
		Threshold:  threshold,
		ForSeconds: forSec,
		Severity:   normalizeSeverity(severity),
		Enabled:    true,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	if err := s.repo.CreateRule(ctx, ru); err != nil {
		return nil, err
	}
	s.invalidateRules()
	return &ru, nil
}

func (s *AlertService) UpdateRule(ctx context.Context, id string, agentID *string, metric, operator string, threshold float64, forSec int, enabled *bool) (*domain.AlertRule, error) {
	return s.UpdateRuleFull(ctx, id, agentID, nil, "", metric, operator, threshold, forSec, "", enabled)
}

func (s *AlertService) UpdateRuleWithOptions(ctx context.Context, id string, agentID *string, targetTag, metric, operator string, threshold float64, forSec int, severity string, enabled *bool) (*domain.AlertRule, error) {
	return s.UpdateRuleFull(ctx, id, agentID, nil, targetTag, metric, operator, threshold, forSec, severity, enabled)
}

func (s *AlertService) UpdateRuleFull(ctx context.Context, id string, agentID, probeID *string, targetTag, metric, operator string, threshold float64, forSec int, severity string, enabled *bool) (*domain.AlertRule, error) {
	existing, err := s.repo.GetRuleByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, errors.New("règle introuvable")
	}
	operator, forSec, err = validateRuleParams(metric, operator, forSec)
	if err != nil {
		return nil, err
	}
	targetTag = strings.TrimSpace(targetTag)
	if isProbeMetric(metric) {
		agentID = nil
		targetTag = ""
		if probeID != nil {
			trimmed := strings.TrimSpace(*probeID)
			if trimmed == "" {
				probeID = nil
			} else {
				probeID = &trimmed
				if s.probes != nil {
					p, err := s.probes.GetByID(ctx, trimmed)
					if err != nil {
						return nil, err
					}
					if p == nil {
						return nil, errors.New("sonde introuvable")
					}
				}
			}
		}
	} else {
		probeID = nil
		if agentID != nil && *agentID != "" {
			targetTag = ""
		}
	}
	sev := existing.Severity
	if strings.TrimSpace(severity) != "" {
		sev = normalizeSeverity(severity)
	}
	en := existing.Enabled
	if enabled != nil {
		en = *enabled
	}
	ru := domain.AlertRule{
		ID:         existing.ID,
		AgentID:    agentID,
		ProbeID:    probeID,
		TargetTag:  targetTag,
		Metric:     metric,
		Operator:   operator,
		Threshold:  threshold,
		ForSeconds: forSec,
		Severity:   normalizeSeverity(sev),
		Enabled:    en,
		CreatedAt:  existing.CreatedAt,
		UpdatedAt:  time.Now().Unix(),
	}
	updated, err := s.repo.UpdateRule(ctx, ru)
	if err != nil {
		return nil, err
	}
	if !updated {
		return nil, errors.New("règle introuvable")
	}
	s.invalidateRules()
	s.clearRuleBreach(id)
	return &ru, nil
}

// ImportRule valide et insère/met à jour une règle importée depuis un fichier JSON.
// Retourne (false, nil) si la règle cible un agent absent sur ce Hub.
func (s *AlertService) ImportRule(ctx context.Context, ru domain.AlertRule) (bool, error) {
	switch ru.Metric {
	case "cpu_pct", "mem_pct", "disk_used_pct", "load_1", "offline",
		"temp_max", "docker_unhealthy", "os_security_updates", "os_reboot_required", "fail2ban_down",
		"smart_failed", "service_down",
		"probe_down", "probe_latency_ms", "probe_tls_expiry":
	default:
		return false, errors.New("métrique d'alerte non supportée")
	}
	switch ru.Operator {
	case "gt", "gte", "lt", "lte":
	default:
		ru.Operator = "gt"
	}
	if ru.ForSeconds < 0 || ru.ForSeconds > 86400 {
		ru.ForSeconds = 120
	}
	if ru.AgentID != nil {
		trimmed := strings.TrimSpace(*ru.AgentID)
		if trimmed == "" {
			ru.AgentID = nil
		} else {
			ru.AgentID = &trimmed
			if s.agents != nil {
				ag, err := s.agents.GetByID(ctx, trimmed)
				if err != nil {
					return false, err
				}
				if ag == nil {
					return false, nil
				}
			}
		}
	}
	if ru.ProbeID != nil {
		trimmed := strings.TrimSpace(*ru.ProbeID)
		if trimmed == "" {
			ru.ProbeID = nil
		} else {
			ru.ProbeID = &trimmed
			if s.probes != nil {
				p, err := s.probes.GetByID(ctx, trimmed)
				if err != nil {
					return false, err
				}
				if p == nil {
					return false, nil
				}
			} else {
				// Sans ProbeRepo configuré, ne pas risquer une violation de clé étrangère sur http_probes.
				return false, nil
			}
		}
	}
	ru.ID = strings.TrimSpace(ru.ID)
	if ru.ID == "" {
		idBytes := make([]byte, 8)
		_, _ = rand.Read(idBytes)
		ru.ID = hex.EncodeToString(idBytes)
	}
	now := time.Now().Unix()
	if ru.CreatedAt <= 0 {
		ru.CreatedAt = now
	}
	ru.UpdatedAt = now
	if err := s.repo.UpsertRule(ctx, ru); err != nil {
		return false, err
	}
	s.invalidateRules()
	return true, nil
}

func (s *AlertService) ListRules(ctx context.Context) ([]domain.AlertRule, error) {
	s.mu.Lock()
	if s.rulesLoaded {
		cp := append([]domain.AlertRule(nil), s.rulesCache...)
		s.mu.Unlock()
		return cp, nil
	}
	s.mu.Unlock()

	rules, err := s.repo.ListRules(ctx)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.rulesCache = append([]domain.AlertRule(nil), rules...)
	s.rulesLoaded = true
	s.mu.Unlock()
	return rules, nil
}

func (s *AlertService) ToggleRule(ctx context.Context, id string, enabled bool) error {
	if err := s.repo.ToggleRule(ctx, id, enabled, time.Now().Unix()); err != nil {
		return err
	}
	s.invalidateRules()
	if !enabled {
		s.clearRuleBreach(id)
	}
	return nil
}

func (s *AlertService) DeleteRule(ctx context.Context, id string) error {
	if err := s.repo.DeleteRule(ctx, id); err != nil {
		return err
	}
	s.invalidateRules()
	s.clearRuleBreach(id)
	return nil
}

func (s *AlertService) clearRuleBreach(id string) {
	s.mu.Lock()
	prefix := id + ":"
	probePrefix := "probe:" + id + ":"
	for k := range s.breachSince {
		if strings.HasPrefix(k, prefix) || strings.HasPrefix(k, probePrefix) {
			delete(s.breachSince, k)
		}
	}
	s.mu.Unlock()
}

func (s *AlertService) invalidateRules() {
	s.mu.Lock()
	s.rulesLoaded = false
	s.rulesCache = nil
	s.mu.Unlock()
}

func (s *AlertService) ListEvents(ctx context.Context, limit int) ([]domain.AlertEvent, error) {
	return s.repo.ListEvents(ctx, limit)
}

func (s *AlertService) ListEventsFiltered(ctx context.Context, f repository.AlertEventFilter) ([]domain.AlertEvent, int, repository.AlertEventCounts, error) {
	return s.repo.ListEventsFiltered(ctx, f)
}

func (s *AlertService) ResolveEvent(ctx context.Context, id int64) (bool, error) {
	return s.repo.ResolveEventByID(ctx, id, time.Now().Unix())
}

func (s *AlertService) DeleteEvent(ctx context.Context, id int64) (bool, error) {
	return s.repo.DeleteEvent(ctx, id)
}

func (s *AlertService) PurgeEvents(ctx context.Context, scope string) (int64, error) {
	return s.repo.PurgeEvents(ctx, scope != "all")
}

func (s *AlertService) PurgeOldResolvedEvents(ctx context.Context, cutoff int64) error {
	return s.repo.PurgeResolvedBefore(ctx, cutoff)
}

func ruleMatchesAgent(ru domain.AlertRule, agID string, agTags []string) bool {
	if ru.AgentID != nil && *ru.AgentID != "" {
		return *ru.AgentID == agID
	}
	if ru.TargetTag != "" {
		for _, t := range agTags {
			if strings.EqualFold(t, ru.TargetTag) {
				return true
			}
		}
		return false
	}
	return true
}

// EvaluateMetrics vérifie toutes les règles actives applicables à cet agent.
func (s *AlertService) EvaluateMetrics(ctx context.Context, ag domain.Agent, sys model.SystemMetrics, containers []model.ContainerStat, exts map[string]json.RawMessage, now int64) {
	var excl domain.AlertExclusions
	tags := ag.Tags
	if s.agents != nil {
		if ac, err := s.agents.GetAlertContext(ctx, ag.ID); err == nil {
			if ac.MaintenanceUntil > now {
				return
			}
			tags = ac.Tags
			excl = ac.Exclusions
		}
	}
	if s.maintenance != nil && s.maintenance.IsAgentInMaintenance(ctx, ag.ID, tags, now) {
		return
	}
	rules, err := s.ListRules(ctx)
	if err != nil {
		return
	}
	for _, ru := range rules {
		if !ru.Enabled || ru.Metric == "offline" || isProbeMetric(ru.Metric) {
			continue
		}
		if !ruleMatchesAgent(ru, ag.ID, tags) {
			continue
		}
		val, ok := extractMetricWithExclusions(ru.Metric, sys, containers, exts, excl)
		if !ok {
			continue
		}
		var breached bool
		switch ru.Metric {
		case "os_reboot_required", "fail2ban_down":
			breached = val >= 1
		case "docker_unhealthy", "os_security_updates", "smart_failed", "service_down":
			breached = val > ru.Threshold
		default:
			breached = compare(val, ru.Operator, ru.Threshold)
		}
		s.handleCondition(ctx, ru, ag, val, breached, now)
	}
}

// CheckOfflineRules évalue les règles de type "offline" périodiquement.
func (s *AlertService) CheckOfflineRules(ctx context.Context) {
	rules, err := s.ListRules(ctx)
	if err != nil {
		return
	}
	agents, err := s.agents.List(ctx)
	if err != nil {
		return
	}
	now := time.Now().Unix()
	for _, ru := range rules {
		if !ru.Enabled || ru.Metric != "offline" {
			continue
		}
		for _, ag := range agents {
			if ag.Status == "pending" || ag.MaintenanceUntil > now {
				continue
			}
			if s.maintenance != nil && s.maintenance.IsAgentInMaintenance(ctx, ag.ID, ag.Tags, now) {
				continue
			}
			if !ruleMatchesAgent(ru, ag.ID, ag.Tags) {
				continue
			}
			isOffline := ag.Status == "offline" || (ag.LastSeenAt > 0 && now-ag.LastSeenAt > int64(max(ru.ForSeconds, 30)))
			offlineSec := float64(0)
			if ag.LastSeenAt > 0 && isOffline {
				offlineSec = float64(now - ag.LastSeenAt)
			}
			s.handleCondition(ctx, ru, ag, offlineSec, isOffline, now)
		}
	}
}

func (s *AlertService) handleCondition(ctx context.Context, ru domain.AlertRule, ag domain.Agent, val float64, breached bool, now int64) {
	key := ru.ID + ":" + ag.ID
	s.mu.Lock()
	if !breached {
		delete(s.breachSince, key)
		s.mu.Unlock()
		resolved, err := s.repo.ResolveOpenEvent(ctx, ru.ID, ag.ID, now)
		if err == nil && resolved && s.bus != nil {
			rid := ru.ID
			s.bus.Publish(domain.Event{
				Type:      domain.EventAlertResolved,
				Severity:  "info",
				AgentID:   ag.ID,
				AgentName: ag.Name,
				RuleID:    &rid,
				Metric:    ru.Metric,
				Value:     val,
				Threshold: ru.Threshold,
				Title:     fmt.Sprintf("[%s] Alerte résolue : %s", ag.Name, metricLabel(ru.Metric)),
				Message:   fmt.Sprintf("Retour à la normale pour %s (valeur actuelle : %.1f)", metricLabel(ru.Metric), val),
				Timestamp: now,
			})
		}
		return
	}

	since, exists := s.breachSince[key]
	if !exists {
		since = now
		s.breachSince[key] = since
	}
	s.mu.Unlock()

	if now-since < int64(ru.ForSeconds) {
		return
	}
	open, err := s.repo.HasOpenEvent(ctx, ru.ID, ag.ID)
	if err != nil || open {
		return
	}

	rid := ru.ID
	sev := "warning"
	if ru.Severity == "warning" || ru.Severity == "critical" {
		sev = ru.Severity
	} else if ru.Metric == "offline" || ru.Metric == "fail2ban_down" || ru.Metric == "smart_failed" || (ru.Metric == "temp_max" && val >= 85) || val >= 95 {
		sev = "critical"
	}
	msg := formatAlertMessage(ag.Name, ru, val)
	if _, err := s.repo.InsertEvent(ctx, domain.AlertEvent{
		RuleID:      &rid,
		AgentID:     ag.ID,
		Severity:    sev,
		State:       "firing",
		Metric:      ru.Metric,
		Value:       val,
		Threshold:   ru.Threshold,
		Message:     msg,
		TriggeredAt: now,
	}); err != nil {
		// Erreur SQLite ou conflit sur l'index partiel unique (déjà firing) : ne pas dupliquer la notification.
		return
	}
	if s.bus != nil {
		s.bus.Publish(domain.Event{
			Type:      domain.EventAlertTriggered,
			Severity:  sev,
			AgentID:   ag.ID,
			AgentName: ag.Name,
			RuleID:    &rid,
			Metric:    ru.Metric,
			Value:     val,
			Threshold: ru.Threshold,
			Title:     fmt.Sprintf("[%s] Alerte %s", ag.Name, metricLabel(ru.Metric)),
			Message:   msg,
			Timestamp: now,
		})
	}
}

// EvaluateProbeCheck évalue les règles d'alerte dédiées aux sondes HTTP/TLS (probe_down, probe_latency_ms, probe_tls_expiry).
// Retourne (handledDown, handledTLS) = true si au moins une règle (active ou désactivée) couvre cette sonde pour ces types.
func (s *AlertService) EvaluateProbeCheck(ctx context.Context, p domain.HTTPProbe, up bool, code int, latencyMs int64, errMsg string, tlsExpiryAt int64, now int64) (handledDown bool, handledTLS bool) {
	rules, err := s.ListRules(ctx)
	if err != nil {
		return false, false
	}
	for _, ru := range rules {
		if !isProbeMetric(ru.Metric) {
			continue
		}
		if ru.ProbeID != nil && *ru.ProbeID != "" && *ru.ProbeID != p.ID {
			continue
		}
		if ru.Metric == "probe_down" {
			handledDown = true
		}
		if ru.Metric == "probe_tls_expiry" {
			handledTLS = true
		}
		if !ru.Enabled {
			continue
		}
		switch ru.Metric {
		case "probe_down":
			val := float64(0)
			if !up {
				val = 1
			}
			s.handleProbeCondition(ctx, ru, p, val, !up, errMsg, code, latencyMs, now)
		case "probe_latency_ms":
			if !up {
				continue
			}
			val := float64(latencyMs)
			s.handleProbeCondition(ctx, ru, p, val, compare(val, ru.Operator, ru.Threshold), errMsg, code, latencyMs, now)
		case "probe_tls_expiry":
			if !up || tlsExpiryAt <= 0 {
				continue
			}
			daysLeft := float64(tlsExpiryAt-now) / 86400.0
			s.handleProbeCondition(ctx, ru, p, daysLeft, compare(daysLeft, ru.Operator, ru.Threshold), errMsg, code, latencyMs, now)
		}
	}
	return handledDown, handledTLS
}

func (s *AlertService) handleProbeCondition(ctx context.Context, ru domain.AlertRule, p domain.HTTPProbe, val float64, breached bool, errMsg string, code int, latencyMs int64, now int64) {
	key := "probe:" + ru.ID + ":" + p.ID
	s.mu.Lock()
	if !breached {
		delete(s.breachSince, key)
		s.mu.Unlock()
		resolved, err := s.repo.ResolveOpenProbeEvent(ctx, ru.ID, p.ID, now)
		if err == nil && resolved && s.bus != nil {
			rid := ru.ID
			msg := fmt.Sprintf("Retour à la normale pour %s (%s)", p.Name, p.URL)
			if ru.Metric == "probe_down" {
				msg = fmt.Sprintf("%s répond à nouveau (HTTP %d, %d ms)", p.URL, code, latencyMs)
			} else if ru.Metric == "probe_latency_ms" {
				msg = fmt.Sprintf("Latence rétablie sur %s : %d ms (seuil %.0f ms)", p.URL, latencyMs, ru.Threshold)
			}
			s.bus.Publish(domain.Event{
				Type:      domain.EventAlertResolved,
				Severity:  "info",
				AgentName: p.Name,
				RuleID:    &rid,
				Metric:    ru.Metric,
				Value:     val,
				Threshold: ru.Threshold,
				Title:     fmt.Sprintf("[Sonde %s] Alerte résolue : %s", p.Name, metricLabel(ru.Metric)),
				Message:   msg,
				Timestamp: now,
			})
		}
		return
	}

	since, exists := s.breachSince[key]
	if !exists {
		since = now
		s.breachSince[key] = since
	}
	s.mu.Unlock()

	if now-since < int64(ru.ForSeconds) {
		return
	}
	open, err := s.repo.HasOpenProbeEvent(ctx, ru.ID, p.ID)
	if err != nil || open {
		return
	}

	rid := ru.ID
	pid := p.ID
	sev := "warning"
	if ru.Severity == "warning" || ru.Severity == "critical" {
		sev = ru.Severity
	} else if ru.Metric == "probe_down" || (ru.Metric == "probe_tls_expiry" && val <= 3) {
		sev = "critical"
	}

	msg := formatProbeAlertMessage(p, ru, val, errMsg)
	if _, err := s.repo.InsertEvent(ctx, domain.AlertEvent{
		RuleID:      &rid,
		ProbeID:     &pid,
		Severity:    sev,
		State:       "firing",
		Metric:      ru.Metric,
		Value:       val,
		Threshold:   ru.Threshold,
		Message:     msg,
		TriggeredAt: now,
	}); err != nil {
		return
	}
	if s.bus != nil {
		s.bus.Publish(domain.Event{
			Type:      domain.EventAlertTriggered,
			Severity:  sev,
			AgentName: p.Name,
			RuleID:    &rid,
			Metric:    ru.Metric,
			Value:     val,
			Threshold: ru.Threshold,
			Title:     fmt.Sprintf("[Sonde %s] %s", p.Name, metricLabel(ru.Metric)),
			Message:   msg,
			Timestamp: now,
		})
	}
}

func formatProbeAlertMessage(p domain.HTTPProbe, ru domain.AlertRule, val float64, errMsg string) string {
	switch ru.Metric {
	case "probe_down":
		if errMsg != "" {
			return fmt.Sprintf("%s est indisponible : %s", p.URL, errMsg)
		}
		return fmt.Sprintf("%s est indisponible.", p.URL)
	case "probe_latency_ms":
		return fmt.Sprintf("Latence élevée sur %s : %.0f ms (seuil %.0f ms).", p.URL, val, ru.Threshold)
	case "probe_tls_expiry":
		return fmt.Sprintf("Le certificat TLS de %s expire dans %.0f jour(s) (seuil %.0f j).", p.URL, val, ru.Threshold)
	default:
		return fmt.Sprintf("%s sur %s : %.1f (seuil %.1f)", metricLabel(ru.Metric), p.Name, val, ru.Threshold)
	}
}

func extractMetricWithExclusions(metric string, sys model.SystemMetrics, containers []model.ContainerStat, exts map[string]json.RawMessage, excl domain.AlertExclusions) (float64, bool) {
	switch metric {
	case "disk_used_pct":
		if len(excl.Disks) > 0 && len(sys.Disks) > 0 {
			exclSet := make(map[string]struct{}, len(excl.Disks))
			for _, d := range excl.Disks {
				exclSet[strings.ToLower(strings.TrimSpace(d))] = struct{}{}
			}
			var maxPct float64
			found := false
			for _, d := range sys.Disks {
				if _, skip := exclSet[strings.ToLower(strings.TrimSpace(d.Mount))]; skip {
					continue
				}
				found = true
				if d.UsedPct > maxPct {
					maxPct = d.UsedPct
				}
			}
			if !found {
				return 0, false
			}
			return maxPct, true
		}
		return sys.DiskUsedPct, true
	case "docker_unhealthy":
		exclSet := make(map[string]struct{}, len(excl.Containers))
		for _, c := range excl.Containers {
			exclSet[strings.ToLower(strings.TrimPrefix(strings.TrimSpace(c), "/"))] = struct{}{}
		}
		var bad float64
		for _, c := range containers {
			norm := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(c.Name), "/"))
			if _, skip := exclSet[norm]; skip {
				continue
			}
			if c.State != "running" || (c.Health != "" && c.Health != "healthy") {
				bad++
			}
		}
		return bad, true
	case "service_down":
		raw, ok := exts["insights"]
		if !ok || len(raw) == 0 {
			return 0, false
		}
		var ins struct {
			Services []struct {
				Name   string `json:"name"`
				Active bool   `json:"active"`
			} `json:"services"`
		}
		if err := json.Unmarshal(raw, &ins); err != nil || len(ins.Services) == 0 {
			return 0, false
		}
		exclSet := make(map[string]struct{}, len(excl.Services))
		for _, s := range excl.Services {
			exclSet[strings.ToLower(strings.TrimSpace(s))] = struct{}{}
		}
		var down float64
		for _, svc := range ins.Services {
			if _, skip := exclSet[strings.ToLower(strings.TrimSpace(svc.Name))]; skip {
				continue
			}
			if !svc.Active {
				down++
			}
		}
		return down, true
	default:
		return extractMetric(metric, sys, containers, exts)
	}
}

func extractMetric(metric string, sys model.SystemMetrics, containers []model.ContainerStat, exts map[string]json.RawMessage) (float64, bool) {
	switch metric {
	case "cpu_pct":
		return sys.CPUPct, true
	case "mem_pct":
		return sys.MemPct, true
	case "disk_used_pct":
		return sys.DiskUsedPct, true
	case "load_1":
		return sys.Load1, true
	case "temp_max":
		raw, ok := exts["insights"]
		if !ok || len(raw) == 0 {
			return 0, false
		}
		var ins struct {
			MaxTempC float64 `json:"max_temp_c"`
		}
		if err := json.Unmarshal(raw, &ins); err != nil || ins.MaxTempC <= 0 {
			return 0, false
		}
		return ins.MaxTempC, true
	case "docker_unhealthy":
		var bad float64
		for _, c := range containers {
			if c.State != "running" || (c.Health != "" && c.Health != "healthy") {
				bad++
			}
		}
		return bad, true
	case "os_security_updates":
		raw, ok := exts["os_updates"]
		if !ok || len(raw) == 0 {
			return 0, false
		}
		var upd struct {
			Security int `json:"security"`
		}
		if err := json.Unmarshal(raw, &upd); err != nil {
			return 0, false
		}
		return float64(upd.Security), true
	case "os_reboot_required":
		raw, ok := exts["os_updates"]
		if !ok || len(raw) == 0 {
			return 0, false
		}
		var upd struct {
			RebootRequired bool `json:"reboot_required"`
		}
		if err := json.Unmarshal(raw, &upd); err != nil {
			return 0, false
		}
		if upd.RebootRequired {
			return 1, true
		}
		return 0, true
	case "fail2ban_down":
		raw, ok := exts["security"]
		if !ok || len(raw) == 0 {
			return 0, false
		}
		var sec struct {
			Fail2ban struct {
				Active bool `json:"active"`
			} `json:"fail2ban"`
		}
		if err := json.Unmarshal(raw, &sec); err != nil {
			return 0, false
		}
		if !sec.Fail2ban.Active {
			return 1, true
		}
		return 0, true
	case "smart_failed":
		raw, ok := exts["insights"]
		if !ok || len(raw) == 0 {
			return 0, false
		}
		var ins struct {
			Smart []struct {
				Device      string `json:"device"`
				Health      string `json:"health"`
				Reallocated int    `json:"reallocated"`
			} `json:"smart"`
		}
		if err := json.Unmarshal(raw, &ins); err != nil || len(ins.Smart) == 0 {
			return 0, false
		}
		var bad float64
		for _, d := range ins.Smart {
			if strings.EqualFold(d.Health, "FAILED") || d.Reallocated > 0 {
				bad++
			}
		}
		return bad, true
	case "service_down":
		raw, ok := exts["insights"]
		if !ok || len(raw) == 0 {
			return 0, false
		}
		var ins struct {
			Services []struct {
				Active bool `json:"active"`
			} `json:"services"`
		}
		if err := json.Unmarshal(raw, &ins); err != nil || len(ins.Services) == 0 {
			return 0, false
		}
		var down float64
		for _, svc := range ins.Services {
			if !svc.Active {
				down++
			}
		}
		return down, true
	default:
		return 0, false
	}
}

func compare(v float64, op string, threshold float64) bool {
	switch op {
	case "gt":
		return v > threshold
	case "gte":
		return v >= threshold
	case "lt":
		return v < threshold
	case "lte":
		return v <= threshold
	default:
		return v > threshold
	}
}

func metricLabel(m string) string {
	switch m {
	case "cpu_pct":
		return "CPU"
	case "mem_pct":
		return "RAM"
	case "disk_used_pct":
		return "Disque"
	case "load_1":
		return "Load Average"
	case "offline":
		return "Serveur hors ligne"
	case "temp_max":
		return "Température max (°C)"
	case "docker_unhealthy":
		return "Conteneurs Docker arrêtés / unhealthy"
	case "os_security_updates":
		return "Mises à jour de sécurité OS"
	case "os_reboot_required":
		return "Redémarrage système requis"
	case "fail2ban_down":
		return "Fail2ban inactif"
	case "smart_failed":
		return "Disque SMART défaillant"
	case "service_down":
		return "Service systemd arrêté"
	case "probe_down":
		return "Sonde indisponible"
	case "probe_latency_ms":
		return "Latence sonde (ms)"
	case "probe_tls_expiry":
		return "Expiration SSL (jours)"
	default:
		return m
	}
}

func formatAlertMessage(agentName string, ru domain.AlertRule, val float64) string {
	switch ru.Metric {
	case "offline":
		return fmt.Sprintf("Le serveur %s est injoignable depuis plus de %d s.", agentName, ru.ForSeconds)
	case "os_reboot_required":
		return fmt.Sprintf("Le serveur %s nécessite un redémarrage système (noyau / bibliothèques).", agentName)
	case "fail2ban_down":
		return fmt.Sprintf("Fail2ban est inactif ou absent sur %s.", agentName)
	case "smart_failed":
		return fmt.Sprintf("%.0f disque(s) en erreur SMART (FAILED ou secteurs réalloués) sur %s.", val, agentName)
	case "service_down":
		return fmt.Sprintf("%.0f service(s) systemd arrêté(s) sur %s.", val, agentName)
	case "docker_unhealthy":
		return fmt.Sprintf("%.0f conteneur(s) arrêté(s) ou unhealthy sur %s.", val, agentName)
	case "os_security_updates":
		return fmt.Sprintf("%.0f mise(s) à jour de sécurité disponible(s) sur %s.", val, agentName)
	case "temp_max":
		return fmt.Sprintf("Température élevée sur %s : %.1f °C (seuil %.1f °C).", agentName, val, ru.Threshold)
	default:
		return fmt.Sprintf("%s sur %s : %.1f (seuil %.1f pendant %d s)", metricLabel(ru.Metric), agentName, val, ru.Threshold, ru.ForSeconds)
	}
}
