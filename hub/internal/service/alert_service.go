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
	repo   *repository.AlertRepo
	agents *repository.AgentRepo
	bus    *EventBus

	mu          sync.Mutex
	breachSince map[string]int64 // "ruleID:agentID" -> unix ts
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

func validateRuleParams(metric, operator string, forSec int) (string, int, error) {
	switch metric {
	case "cpu_pct", "mem_pct", "disk_used_pct", "load_1", "offline",
		"temp_max", "docker_unhealthy", "os_security_updates", "os_reboot_required", "fail2ban_down":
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
	operator, forSec, err := validateRuleParams(metric, operator, forSec)
	if err != nil {
		return nil, err
	}
	targetTag = strings.TrimSpace(targetTag)
	if agentID != nil && *agentID != "" {
		targetTag = ""
	}
	idBytes := make([]byte, 8)
	_, _ = rand.Read(idBytes)
	now := time.Now().Unix()
	ru := domain.AlertRule{
		ID:         hex.EncodeToString(idBytes),
		AgentID:    agentID,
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
	return s.UpdateRuleWithOptions(ctx, id, agentID, "", metric, operator, threshold, forSec, "", enabled)
}

func (s *AlertService) UpdateRuleWithOptions(ctx context.Context, id string, agentID *string, targetTag, metric, operator string, threshold float64, forSec int, severity string, enabled *bool) (*domain.AlertRule, error) {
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
	if agentID != nil && *agentID != "" {
		targetTag = ""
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
		"temp_max", "docker_unhealthy", "os_security_updates", "os_reboot_required", "fail2ban_down":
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
	for k := range s.breachSince {
		if strings.HasPrefix(k, prefix) {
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
	rules, err := s.ListRules(ctx)
	if err != nil {
		return
	}
	for _, ru := range rules {
		if !ru.Enabled || ru.Metric == "offline" {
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
		case "docker_unhealthy", "os_security_updates":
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
	} else if ru.Metric == "offline" || ru.Metric == "fail2ban_down" || (ru.Metric == "temp_max" && val >= 85) || val >= 95 {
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
