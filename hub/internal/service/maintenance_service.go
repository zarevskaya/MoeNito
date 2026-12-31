package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"moenito/hub/internal/domain"
	"moenito/hub/internal/repository"
)

type MaintenanceService struct {
	repo *repository.MaintenanceRepo

	mu     sync.Mutex
	cache  []domain.MaintenanceWindow
	loaded bool
}

func NewMaintenanceService(repo *repository.MaintenanceRepo) *MaintenanceService {
	return &MaintenanceService{repo: repo}
}

func (s *MaintenanceService) invalidate() {
	s.mu.Lock()
	s.loaded = false
	s.cache = nil
	s.mu.Unlock()
}

func (s *MaintenanceService) List(ctx context.Context) ([]domain.MaintenanceWindow, error) {
	s.mu.Lock()
	if s.loaded {
		cp := append([]domain.MaintenanceWindow(nil), s.cache...)
		s.mu.Unlock()
		return cp, nil
	}
	s.mu.Unlock()

	list, err := s.repo.List(ctx)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.cache = append([]domain.MaintenanceWindow(nil), list...)
	s.loaded = true
	s.mu.Unlock()
	return list, nil
}

func parseHHMM(s string) (int, error) {
	parts := strings.Split(strings.TrimSpace(s), ":")
	if len(parts) != 2 {
		return 0, errors.New("format horaire invalide (HH:MM requis)")
	}
	h, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, errors.New("heure invalide (00:00 à 23:59)")
	}
	return h*60 + m, nil
}

func normalizeDaysOfWeek(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "0,1,2,3,4,5,6", nil
	}
	seen := make(map[int]bool)
	for _, p := range strings.Split(raw, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		d, err := strconv.Atoi(p)
		if err != nil || d < 0 || d > 6 {
			return "", errors.New("jours de la semaine invalides (0=Dim .. 6=Sam)")
		}
		seen[d] = true
	}
	if len(seen) == 0 {
		return "", errors.New("sélectionnez au moins un jour de la semaine")
	}
	out := make([]string, 0, len(seen))
	for d := 0; d <= 6; d++ {
		if seen[d] {
			out = append(out, strconv.Itoa(d))
		}
	}
	return strings.Join(out, ","), nil
}

func validateMaintenanceInput(name string, agentID *string, targetTag, days, startTime, endTime, tz string) (string, *string, string, string, string, string, string, error) {
	name = strings.TrimSpace(name)
	if len(name) < 1 || len(name) > 64 {
		return "", nil, "", "", "", "", "", errors.New("le nom de la fenêtre doit contenir entre 1 et 64 caractères")
	}
	if agentID != nil {
		trimmed := strings.TrimSpace(*agentID)
		if trimmed == "" {
			agentID = nil
		} else {
			agentID = &trimmed
			targetTag = ""
		}
	}
	targetTag = strings.TrimSpace(targetTag)
	normDays, err := normalizeDaysOfWeek(days)
	if err != nil {
		return "", nil, "", "", "", "", "", err
	}
	sm, err := parseHHMM(startTime)
	if err != nil {
		return "", nil, "", "", "", "", "", fmt.Errorf("heure de début : %w", err)
	}
	em, err := parseHHMM(endTime)
	if err != nil {
		return "", nil, "", "", "", "", "", fmt.Errorf("heure de fin : %w", err)
	}
	if sm == em {
		return "", nil, "", "", "", "", "", errors.New("l'heure de début et de fin doivent être différentes")
	}
	tz = strings.TrimSpace(tz)
	if tz == "" {
		tz = "Local"
	}
	if tz != "Local" && tz != "UTC" {
		if _, err := time.LoadLocation(tz); err != nil {
			return "", nil, "", "", "", "", "", errors.New("fuseau horaire IANA invalide (ex. Europe/Paris ou UTC)")
		}
	}
	return name, agentID, targetTag, normDays, fmt.Sprintf("%02d:%02d", sm/60, sm%60), fmt.Sprintf("%02d:%02d", em/60, em%60), tz, nil
}

func (s *MaintenanceService) Create(ctx context.Context, name string, agentID *string, targetTag, days, startTime, endTime, tz string) (*domain.MaintenanceWindow, error) {
	name, agentID, targetTag, normDays, st, et, tz, err := validateMaintenanceInput(name, agentID, targetTag, days, startTime, endTime, tz)
	if err != nil {
		return nil, err
	}
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	now := time.Now().Unix()
	m := domain.MaintenanceWindow{
		ID:         hex.EncodeToString(b),
		Name:       name,
		AgentID:    agentID,
		TargetTag:  targetTag,
		DaysOfWeek: normDays,
		StartTime:  st,
		EndTime:    et,
		Timezone:   tz,
		Enabled:    true,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	if err := s.repo.Create(ctx, m); err != nil {
		return nil, err
	}
	s.invalidate()
	return &m, nil
}

func (s *MaintenanceService) Update(ctx context.Context, id, name string, agentID *string, targetTag, days, startTime, endTime, tz string, enabled *bool) (*domain.MaintenanceWindow, error) {
	existing, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, errors.New("fenêtre de maintenance introuvable")
	}
	name, agentID, targetTag, normDays, st, et, tz, err := validateMaintenanceInput(name, agentID, targetTag, days, startTime, endTime, tz)
	if err != nil {
		return nil, err
	}
	en := existing.Enabled
	if enabled != nil {
		en = *enabled
	}
	existing.Name = name
	existing.AgentID = agentID
	existing.TargetTag = targetTag
	existing.DaysOfWeek = normDays
	existing.StartTime = st
	existing.EndTime = et
	existing.Timezone = tz
	existing.Enabled = en
	existing.UpdatedAt = time.Now().Unix()
	ok, err := s.repo.Update(ctx, *existing)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errors.New("fenêtre de maintenance introuvable")
	}
	s.invalidate()
	return existing, nil
}

func (s *MaintenanceService) Delete(ctx context.Context, id string) error {
	if err := s.repo.Delete(ctx, id); err != nil {
		return err
	}
	s.invalidate()
	return nil
}

// IsAgentInMaintenance retourne true si une fenêtre planifiée active couvre cet agent à l'instant now.
func (s *MaintenanceService) IsAgentInMaintenance(ctx context.Context, agentID string, agentTags []string, now int64) bool {
	list, err := s.List(ctx)
	if err != nil || len(list) == 0 {
		return false
	}
	ts := time.Unix(now, 0)
	for _, w := range list {
		if !w.Enabled {
			continue
		}
		if !windowMatchesAgent(w, agentID, agentTags) {
			continue
		}
		if windowActiveAt(w, ts) {
			return true
		}
	}
	return false
}

func windowMatchesAgent(w domain.MaintenanceWindow, agentID string, agentTags []string) bool {
	if w.AgentID != nil && *w.AgentID != "" {
		return *w.AgentID == agentID
	}
	if w.TargetTag != "" {
		for _, t := range agentTags {
			if strings.EqualFold(t, w.TargetTag) {
				return true
			}
		}
		return false
	}
	return true
}

func windowActiveAt(w domain.MaintenanceWindow, ts time.Time) bool {
	loc := time.Local
	if w.Timezone == "UTC" {
		loc = time.UTC
	} else if w.Timezone != "" && w.Timezone != "Local" {
		if l, err := time.LoadLocation(w.Timezone); err == nil {
			loc = l
		}
	}
	local := ts.In(loc)
	sm, err1 := parseHHMM(w.StartTime)
	em, err2 := parseHHMM(w.EndTime)
	if err1 != nil || err2 != nil {
		return false
	}
	curMin := local.Hour()*60 + local.Minute()
	daySet := make(map[int]bool)
	for _, p := range strings.Split(w.DaysOfWeek, ",") {
		if d, err := strconv.Atoi(strings.TrimSpace(p)); err == nil {
			daySet[d] = true
		}
	}
	today := int(local.Weekday())
	if sm < em {
		return daySet[today] && curMin >= sm && curMin < em
	}
	// Plage à cheval sur minuit (ex. 23:00 -> 02:00)
	yesterday := (today + 6) % 7
	return (daySet[today] && curMin >= sm) || (daySet[yesterday] && curMin < em)
}
