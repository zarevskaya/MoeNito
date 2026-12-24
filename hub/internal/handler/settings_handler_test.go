package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"moenito/hub/internal/config"
	"moenito/hub/internal/db"
	"moenito/hub/internal/domain"
	"moenito/hub/internal/hubstate"
	"moenito/hub/internal/repository"
	"moenito/hub/internal/service"
)

func newTestSettingsHandler(t *testing.T) (*SettingsHandler, *repository.SettingsRepo, *service.AlertService, string) {
	t.Helper()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "moenito.db")
	sqlDB, err := db.Open(dbPath)
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.Migrate(sqlDB); err != nil {
		t.Fatalf("db.Migrate: %v", err)
	}
	settingsRepo := repository.NewSettingsRepo(sqlDB)
	alertRepo := repository.NewAlertRepo(sqlDB)
	agentRepo := repository.NewAgentRepo(sqlDB)
	alertSvc := service.NewAlertService(alertRepo, agentRepo, nil)
	cfg := &config.Config{DataDir: dir, DBPath: dbPath}
	h := NewSettingsHandler(settingsRepo, alertSvc, sqlDB, hubstate.NewRegistry(), cfg, nil, nil)
	return h, settingsRepo, alertSvc, dir
}

func TestBackupDB(t *testing.T) {
	h, settingsRepo, _, dir := newTestSettingsHandler(t)
	if err := settingsRepo.Set(context.Background(), "instance_name", "TestHub", 1700000000); err != nil {
		t.Fatalf("set setting: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/settings/backup", nil)
	rec := httptest.NewRecorder()
	h.BackupDB(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.Bytes()
	if !bytes.HasPrefix(body, []byte("SQLite format 3\x00")) {
		t.Fatalf("response is not a valid SQLite file (len=%d)", len(body))
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("readdir: %v", err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".moenito-backup-") {
			t.Fatalf("leftover temp backup file: %s", e.Name())
		}
	}
}

func TestExportAndImportConfig(t *testing.T) {
	h1, settingsRepo1, alertSvc1, _ := newTestSettingsHandler(t)
	ctx := context.Background()

	_ = settingsRepo1.Set(ctx, "instance_name", "MonHub", 1700000000)
	_ = settingsRepo1.Set(ctx, "ui_accent", "emerald", 1700000000)
	_ = settingsRepo1.Set(ctx, "admin_totp_secret", "SHOULD_NOT_EXPORT", 1700000000)
	if _, err := alertSvc1.CreateRule(ctx, nil, "cpu_pct", "gt", 85, 60); err != nil {
		t.Fatalf("CreateRule: %v", err)
	}
	if err := settingsRepo1.SaveChannel(ctx, domain.NotificationChannel{
		ID:        "ch1",
		Kind:      "log",
		Name:      "Journal",
		Enabled:   true,
		Config:    "{}",
		Events:    []string{"alert.triggered"},
		CreatedAt: 1700000000,
		UpdatedAt: 1700000000,
	}, ""); err != nil {
		t.Fatalf("SaveChannel: %v", err)
	}

	expReq := httptest.NewRequest(http.MethodGet, "/api/v1/settings/export", nil)
	expRec := httptest.NewRecorder()
	h1.ExportConfig(expRec, expReq)
	if expRec.Code != http.StatusOK {
		t.Fatalf("export status %d", expRec.Code)
	}
	if strings.Contains(expRec.Body.String(), "SHOULD_NOT_EXPORT") {
		t.Fatalf("export leaked admin_totp_secret")
	}

	// Import into a fresh Hub instance, plus an agent-specific rule whose agent doesn't exist
	var exported map[string]any
	if err := json.Unmarshal(expRec.Body.Bytes(), &exported); err != nil {
		t.Fatalf("unmarshal export: %v", err)
	}
	rules := exported["alert_rules"].([]any)
	rules = append(rules, map[string]any{
		"id":          "missing-agent-rule",
		"agent_id":    "nonexistent-agent",
		"metric":      "mem_pct",
		"operator":    "gt",
		"threshold":   90,
		"for_seconds": 60,
		"enabled":     true,
	})
	exported["alert_rules"] = rules
	settingsMap := exported["settings"].(map[string]any)
	settingsMap["admin_totp_secret"] = "INJECTED"

	rawImport, _ := json.Marshal(exported)

	h2, settingsRepo2, alertSvc2, _ := newTestSettingsHandler(t)
	impReq := httptest.NewRequest(http.MethodPost, "/api/v1/settings/import", bytes.NewReader(rawImport))
	impRec := httptest.NewRecorder()
	h2.ImportConfig(impRec, impReq)
	if impRec.Code != http.StatusOK {
		t.Fatalf("import status %d: %s", impRec.Code, impRec.Body.String())
	}

	var res struct {
		OK               bool `json:"ok"`
		SettingsImported int  `json:"settings_imported"`
		RulesImported    int  `json:"rules_imported"`
		RulesSkipped     int  `json:"rules_skipped"`
		ChannelsImported int  `json:"channels_imported"`
	}
	if err := json.Unmarshal(impRec.Body.Bytes(), &res); err != nil {
		t.Fatalf("decode import resp: %v", err)
	}
	if !res.OK || res.SettingsImported != 2 || res.RulesImported != 1 || res.RulesSkipped != 1 || res.ChannelsImported != 1 {
		t.Fatalf("unexpected import summary: %+v", res)
	}

	all2, err := settingsRepo2.GetAll(ctx)
	if err != nil {
		t.Fatalf("GetAll: %v", err)
	}
	if _, leaked := all2["admin_totp_secret"]; leaked {
		t.Fatalf("disallowed key admin_totp_secret was imported")
	}
	if string(all2["instance_name"]) != `"MonHub"` {
		t.Fatalf("expected instance_name MonHub, got %s", string(all2["instance_name"]))
	}

	rules2, err := alertSvc2.ListRules(ctx)
	if err != nil {
		t.Fatalf("ListRules: %v", err)
	}
	if len(rules2) != 1 || rules2[0].Metric != "cpu_pct" {
		t.Fatalf("unexpected imported rules: %+v", rules2)
	}
}

func TestSettingsGetAndExportFilterTOTPLastStep(t *testing.T) {
	h, settingsRepo, _, _ := newTestSettingsHandler(t)
	ctx := context.Background()
	_ = settingsRepo.Set(ctx, "admin_totp_last_step", int64(12345678), 1700000000)

	getReq := httptest.NewRequest(http.MethodGet, "/api/v1/settings", nil)
	getRec := httptest.NewRecorder()
	h.Get(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("get status %d", getRec.Code)
	}
	if strings.Contains(getRec.Body.String(), "admin_totp_last_step") {
		t.Fatalf("Get leaked admin_totp_last_step")
	}

	expReq := httptest.NewRequest(http.MethodGet, "/api/v1/settings/export", nil)
	expRec := httptest.NewRecorder()
	h.ExportConfig(expRec, expReq)
	if expRec.Code != http.StatusOK {
		t.Fatalf("export status %d", expRec.Code)
	}
	if strings.Contains(expRec.Body.String(), "admin_totp_last_step") {
		t.Fatalf("ExportConfig leaked admin_totp_last_step")
	}
}

func TestBackupDBConcurrentReturns429(t *testing.T) {
	h, _, _, _ := newTestSettingsHandler(t)
	h.backupMu.Lock()
	defer h.backupMu.Unlock()

	req := httptest.NewRequest(http.MethodPost, "/api/v1/settings/backup", nil)
	rec := httptest.NewRecorder()
	h.BackupDB(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 when backup in progress, got %d", rec.Code)
	}
}

func TestSecurityHeadersHSTS(t *testing.T) {
	cfg := &config.Config{TrustProxy: true}
	mw := securityHeaders(cfg)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// Plain HTTP: no HSTS
	reqHTTP := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	recHTTP := httptest.NewRecorder()
	mw.ServeHTTP(recHTTP, reqHTTP)
	if got := recHTTP.Header().Get("Strict-Transport-Security"); got != "" {
		t.Fatalf("expected no HSTS on plain HTTP, got %q", got)
	}

	// HTTPS via trusted proxy: HSTS set
	reqHTTPS := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	reqHTTPS.Header.Set("X-Forwarded-Proto", "https")
	recHTTPS := httptest.NewRecorder()
	mw.ServeHTTP(recHTTPS, reqHTTPS)
	want := "max-age=31536000; includeSubDomains"
	if got := recHTTPS.Header().Get("Strict-Transport-Security"); got != want {
		t.Fatalf("expected HSTS %q, got %q", want, got)
	}
}
