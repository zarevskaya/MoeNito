package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"moenito/hub/internal/config"
	"moenito/hub/internal/db"
	"moenito/hub/internal/domain"
	"moenito/hub/internal/hubstate"
	"moenito/hub/internal/repository"
	"moenito/hub/internal/service"
)

func TestLot4SecurityAndEndpoints(t *testing.T) {
	ctx := context.Background()
	sqlDB, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	if err := db.Migrate(sqlDB); err != nil {
		t.Fatal(err)
	}

	userRepo := repository.NewUserRepo(sqlDB)
	sessionRepo := repository.NewSessionRepo(sqlDB)
	agentRepo := repository.NewAgentRepo(sqlDB)
	metricsRepo := repository.NewMetricsRepo(sqlDB)
	alertRepo := repository.NewAlertRepo(sqlDB)
	probeRepo := repository.NewProbeRepo(sqlDB)
	tokenRepo := repository.NewAPITokenRepo(sqlDB)
	settingsRepo := repository.NewSettingsRepo(sqlDB)

	state := hubstate.NewRegistry()
	authSvc := service.NewAuthService(userRepo, sessionRepo, time.Hour, settingsRepo, nil)
	agentSvc := service.NewAgentService(agentRepo, metricsRepo, state)
	probeSvc := service.NewProbeService(probeRepo, nil, nil)
	alertSvc := service.NewAlertService(alertRepo, agentRepo, nil)

	now := time.Now().Unix()
	_ = agentRepo.Create(ctx, domain.Agent{
		ID: "ag1", Name: `Prod "Web"`, Hostname: "secret-internal.lan", OS: "Debian 13",
		TokenHash: "h1", TokenPrefix: "mnt_1", Status: "online", LastSeenAt: now, CreatedAt: now, UpdatedAt: now,
	})
	_ = probeRepo.Create(ctx, domain.HTTPProbe{
		ID: "pr1", Name: "Nextcloud", Kind: "http", URL: "https://internal-secret.lan/health",
		IntervalSec: 60, TimeoutSec: 10, ExpectedStatus: 200, Enabled: true, LastStatus: "up", LastLatencyMs: 42, LastCheckedAt: now, CreatedAt: now, UpdatedAt: now,
	})

	cfg := &config.Config{SessionTTL: time.Hour}
	router := NewRouter(RouterDeps{
		Cfg:          cfg,
		AuthSvc:      authSvc,
		APITokenRepo: tokenRepo,
		AuthH:        NewAuthHandler(authSvc, cfg, "1.1.0"),
		AgentH:       NewAgentHandler(agentSvc, cfg, "1.1.0"),
		AlertH:       NewAlertHandler(alertSvc),
		ProbeH:       NewProbeHandler(probeSvc),
		IntegrationH: NewIntegrationHandler(tokenRepo, agentSvc, probeSvc, alertSvc, settingsRepo),
		StatusPageH:  NewStatusPageHandler(settingsRepo, agentSvc, probeSvc),
		SettingsH:    NewSettingsHandler(settingsRepo, agentRepo, alertSvc, sqlDB, state, cfg, nil, nil),
		WSAgentH:     NewWSAgentHandler(nil, nil, nil, state, cfg, nil),
	})

	// 1. Page de statut publique désactivée par défaut => 404
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/public/status", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 when status page disabled, got %d", rec.Code)
	}

	// Active la page de statut pour ag1 et pr1
	_ = settingsRepo.Set(ctx, "status_page_enabled", true, now)
	_ = settingsRepo.Set(ctx, "status_page_agent_ids", []string{"ag1"}, now)
	_ = settingsRepo.Set(ctx, "status_page_probe_ids", []string{"pr1"}, now)

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/public/status", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for public status page, got %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	// Vérification sécurité : aucune fuite d'URL interne, hostname ou OS
	if strings.Contains(body, "secret-internal.lan") || strings.Contains(body, "internal-secret.lan") || strings.Contains(body, "Debian 13") {
		t.Fatalf("public status page leaked sensitive data: %s", body)
	}
	if !strings.Contains(body, "Nextcloud") {
		t.Fatalf("expected selected probe in public status page: %s", body)
	}

	// 2. /metrics sans auth => 401
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on /metrics without auth, got %d", rec.Code)
	}

	// 3. Token API lecture seule (scope "metrics" uniquement)
	_, metricsToken, err := tokenRepo.Create(ctx, "Prometheus", "metrics")
	if err != nil {
		t.Fatal(err)
	}

	// Autorisé sur /metrics
	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	req.Header.Set("Authorization", "Bearer "+metricsToken)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /metrics with metrics token, got %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `moenito_agent_up{agent_id="ag1",agent_name="Prod \"Web\""} 1`) {
		t.Fatalf("expected escaped prometheus label in /metrics, got:\n%s", rec.Body.String())
	}

	// Refusé sur /api/v1/readonly/summary (scope "read" manquant)
	req = httptest.NewRequest(http.MethodGet, "/api/v1/readonly/summary", nil)
	req.Header.Set("Authorization", "Bearer "+metricsToken)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on /readonly/summary with metrics-only token, got %d", rec.Code)
	}

	// Refusé sur les routes admin (ex. GET /api/v1/settings, GET /api/v1/tokens)
	_, readToken, err := tokenRepo.Create(ctx, "Homepage", "read")
	if err != nil {
		t.Fatal(err)
	}
	req = httptest.NewRequest(http.MethodGet, "/api/v1/settings", nil)
	req.Header.Set("Authorization", "Bearer "+readToken)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected read-only API token to be rejected on admin /settings, got %d", rec.Code)
	}

	// Autorisé sur /api/v1/readonly/summary
	req = httptest.NewRequest(http.MethodGet, "/api/v1/readonly/summary", nil)
	req.Header.Set("X-API-Key", readToken)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /readonly/summary with read token, got %d", rec.Code)
	}
	var sum map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &sum); err != nil {
		t.Fatal(err)
	}
	if int(sum["agents_online"].(float64)) != 1 || int(sum["probes_up"].(float64)) != 1 {
		t.Fatalf("unexpected readonly summary: %+v", sum)
	}
}
