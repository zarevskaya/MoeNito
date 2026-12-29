package service

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"moenito/hub/internal/domain"
	"moenito/hub/internal/repository"
)

type ProbeService struct {
	repo   *repository.ProbeRepo
	bus    *EventBus
	alerts *AlertService
	log    *slog.Logger

	mu          sync.Mutex
	tlsWarnedAt map[string]int64 // probeID -> unix ts du dernier avertissement SSL
}

func (s *ProbeService) SetAlerts(a *AlertService) {
	s.alerts = a
}

func NewProbeService(repo *repository.ProbeRepo, bus *EventBus, log *slog.Logger) *ProbeService {
	if log == nil {
		log = slog.Default()
	}
	return &ProbeService{
		repo:        repo,
		bus:         bus,
		log:         log,
		tlsWarnedAt: make(map[string]int64),
	}
}

func validateProbeInput(name, rawURL string, intervalSec, timeoutSec, expectedStatus, tlsWarnDays int) (string, string, int, int, int, int, error) {
	name = strings.TrimSpace(name)
	if len(name) < 1 || len(name) > 64 {
		return "", "", 0, 0, 0, 0, errors.New("le nom de la sonde doit contenir entre 1 et 64 caractères")
	}
	rawURL = strings.TrimSpace(rawURL)
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", "", 0, 0, 0, 0, errors.New("URL invalide (http:// ou https:// requis)")
	}
	if intervalSec < 15 {
		intervalSec = 60
	}
	if intervalSec > 86400 {
		intervalSec = 86400
	}
	if timeoutSec < 2 || timeoutSec > 60 {
		timeoutSec = 10
	}
	if expectedStatus < 0 || expectedStatus > 599 {
		expectedStatus = 200
	}
	if tlsWarnDays < 0 || tlsWarnDays > 365 {
		tlsWarnDays = 14
	}
	return name, rawURL, intervalSec, timeoutSec, expectedStatus, tlsWarnDays, nil
}

func (s *ProbeService) List(ctx context.Context) ([]domain.HTTPProbe, error) {
	list, err := s.repo.List(ctx)
	if err != nil {
		return nil, err
	}
	uptimes, _ := s.repo.UptimeSinceBatch(ctx, time.Now().Unix()-86400)
	for i := range list {
		if u, ok := uptimes[list[i].ID]; ok {
			val := u
			list[i].Uptime24h = &val
		}
		if checks, err := s.repo.ListRecentChecks(ctx, list[i].ID, 30); err == nil {
			list[i].RecentChecks = checks
		}
	}
	return list, nil
}

func (s *ProbeService) Create(ctx context.Context, name, rawURL string, intervalSec, timeoutSec, expectedStatus, tlsWarnDays int) (*domain.HTTPProbe, error) {
	name, rawURL, intervalSec, timeoutSec, expectedStatus, tlsWarnDays, err := validateProbeInput(name, rawURL, intervalSec, timeoutSec, expectedStatus, tlsWarnDays)
	if err != nil {
		return nil, err
	}
	idBytes := make([]byte, 8)
	_, _ = rand.Read(idBytes)
	now := time.Now().Unix()
	p := domain.HTTPProbe{
		ID:             hex.EncodeToString(idBytes),
		Name:           name,
		URL:            rawURL,
		IntervalSec:    intervalSec,
		TimeoutSec:     timeoutSec,
		ExpectedStatus: expectedStatus,
		TLSWarnDays:    tlsWarnDays,
		Enabled:        true,
		LastStatus:     "pending",
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if err := s.repo.Create(ctx, p); err != nil {
		return nil, err
	}
	// Exécute un premier check immédiat en arrière-plan pour un retour instantané
	go func(probe domain.HTTPProbe) {
		cctx, cancel := context.WithTimeout(context.Background(), time.Duration(probe.TimeoutSec+5)*time.Second)
		defer cancel()
		_, _ = s.CheckOne(cctx, probe)
	}(p)
	return &p, nil
}

func (s *ProbeService) Update(ctx context.Context, id, name, rawURL string, intervalSec, timeoutSec, expectedStatus, tlsWarnDays int, enabled *bool) (*domain.HTTPProbe, error) {
	existing, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, errors.New("sonde introuvable")
	}
	name, rawURL, intervalSec, timeoutSec, expectedStatus, tlsWarnDays, err = validateProbeInput(name, rawURL, intervalSec, timeoutSec, expectedStatus, tlsWarnDays)
	if err != nil {
		return nil, err
	}
	en := existing.Enabled
	if enabled != nil {
		en = *enabled
	}
	existing.Name = name
	existing.URL = rawURL
	existing.IntervalSec = intervalSec
	existing.TimeoutSec = timeoutSec
	existing.ExpectedStatus = expectedStatus
	existing.TLSWarnDays = tlsWarnDays
	existing.Enabled = en
	existing.UpdatedAt = time.Now().Unix()
	ok, err := s.repo.Update(ctx, *existing)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errors.New("sonde introuvable")
	}
	return existing, nil
}

func (s *ProbeService) Delete(ctx context.Context, id string) error {
	s.mu.Lock()
	delete(s.tlsWarnedAt, id)
	s.mu.Unlock()
	return s.repo.Delete(ctx, id)
}

func (s *ProbeService) CheckNow(ctx context.Context, id string) (*domain.HTTPProbe, error) {
	p, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, errors.New("sonde introuvable")
	}
	if _, err := s.CheckOne(ctx, *p); err != nil {
		return nil, err
	}
	updated, err := s.repo.GetByID(ctx, id)
	if err != nil || updated == nil {
		return updated, err
	}
	if checks, err := s.repo.ListRecentChecks(ctx, id, 30); err == nil {
		updated.RecentChecks = checks
	}
	return updated, nil
}

func (s *ProbeService) Run(ctx context.Context) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.runDueChecks(ctx)
		}
	}
}

func (s *ProbeService) runDueChecks(ctx context.Context) {
	list, err := s.repo.List(ctx)
	if err != nil {
		return
	}
	now := time.Now().Unix()
	sem := make(chan struct{}, 6)
	var wg sync.WaitGroup
	for _, p := range list {
		if !p.Enabled {
			continue
		}
		if p.LastCheckedAt > 0 && now-p.LastCheckedAt < int64(p.IntervalSec) {
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(probe domain.HTTPProbe) {
			defer wg.Done()
			defer func() { <-sem }()
			cctx, cancel := context.WithTimeout(ctx, time.Duration(probe.TimeoutSec+5)*time.Second)
			defer cancel()
			_, _ = s.CheckOne(cctx, probe)
		}(p)
	}
	wg.Wait()
}

func (s *ProbeService) CheckOne(ctx context.Context, p domain.HTTPProbe) (bool, error) {
	timeout := time.Duration(p.TimeoutSec) * time.Second
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	client := &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12},
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.URL, nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("User-Agent", "MoeNito-Probe/1.0")

	start := time.Now()
	resp, err := client.Do(req)
	latencyMs := time.Since(start).Milliseconds()
	now := time.Now().Unix()

	up := false
	code := 0
	errMsg := ""
	var tlsExpiryAt int64

	if err != nil {
		errMsg = err.Error()
		if len(errMsg) > 200 {
			errMsg = errMsg[:200]
		}
	} else {
		defer resp.Body.Close()
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		code = resp.StatusCode
		if p.ExpectedStatus == 0 {
			up = code >= 200 && code < 400
		} else {
			up = code == p.ExpectedStatus
		}
		if !up {
			errMsg = fmt.Sprintf("HTTP %d (attendu %d)", code, p.ExpectedStatus)
		}
		if resp.TLS != nil && len(resp.TLS.PeerCertificates) > 0 {
			tlsExpiryAt = resp.TLS.PeerCertificates[0].NotAfter.Unix()
		}
	}

	if recErr := s.repo.RecordCheck(ctx, p.ID, up, code, latencyMs, errMsg, tlsExpiryAt, now); recErr != nil {
		return up, recErr
	}

	var handledDown, handledTLS bool
	if s.alerts != nil {
		handledDown, handledTLS = s.alerts.EvaluateProbeCheck(ctx, p, up, code, latencyMs, errMsg, tlsExpiryAt, now)
	}

	if s.bus != nil {
		if !handledDown && !up && p.LastStatus != "down" {
			s.bus.Publish(domain.Event{
				Type:      domain.EventAlertTriggered,
				Severity:  "critical",
				AgentName: p.Name,
				Metric:    "http_probe",
				Title:     fmt.Sprintf("[Sonde %s] Service indisponible", p.Name),
				Message:   fmt.Sprintf("%s est inaccessible : %s", p.URL, errMsg),
				Timestamp: now,
			})
		} else if !handledDown && up && p.LastStatus == "down" {
			s.bus.Publish(domain.Event{
				Type:      domain.EventAlertResolved,
				Severity:  "info",
				AgentName: p.Name,
				Metric:    "http_probe",
				Title:     fmt.Sprintf("[Sonde %s] Service rétabli", p.Name),
				Message:   fmt.Sprintf("%s répond à nouveau (HTTP %d, %d ms)", p.URL, code, latencyMs),
				Timestamp: now,
			})
		}

		// Alerte expiration certificat TLS par défaut (au plus 1 fois / 24h) si aucune règle probe_tls_expiry n'est définie
		if !handledTLS && up && tlsExpiryAt > 0 && p.TLSWarnDays > 0 {
			daysLeft := int((tlsExpiryAt - now) / 86400)
			if daysLeft <= p.TLSWarnDays {
				s.mu.Lock()
				lastWarn := s.tlsWarnedAt[p.ID]
				shouldWarn := now-lastWarn >= 86400
				if shouldWarn {
					s.tlsWarnedAt[p.ID] = now
				}
				s.mu.Unlock()
				if shouldWarn {
					sev := "warning"
					if daysLeft <= 3 {
						sev = "critical"
					}
					s.bus.Publish(domain.Event{
						Type:      domain.EventAlertTriggered,
						Severity:  sev,
						AgentName: p.Name,
						Metric:    "tls_expiry",
						Title:     fmt.Sprintf("[SSL %s] Certificat expire bientôt", p.Name),
						Message:   fmt.Sprintf("Le certificat TLS de %s expire dans %d jour(s).", p.URL, daysLeft),
						Timestamp: now,
					})
				}
			}
		}
	}

	return up, nil
}

func (s *ProbeService) PurgeOldChecks(ctx context.Context, cutoff int64) error {
	return s.repo.PurgeOldChecks(ctx, cutoff)
}
