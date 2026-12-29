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
	"moenito/hub/internal/service/notifiers"
)

func newTestSettingsHandler(t *testing.T) (*SettingsHandler, *repository.SettingsRepo, *repository.AgentRepo, *service.AlertService, *notifiers.SecretCipher, string) {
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
	cipher, err := notifiers.NewSecretCipher(dir, "")
	if err != nil {
		t.Fatalf("NewSecretCipher: %v", err)
	}
	cfg := &config.Config{DataDir: dir, DBPath: dbPath}
	h := NewSettingsHandler(settingsRepo, agentRepo, alertSvc, sqlDB, hubstate.NewRegistry(), cfg, cipher, nil)
	return h, settingsRepo, agentRepo, alertSvc, cipher, dir
}

func TestBackupDB(t *testing.T) {
	h, settingsRepo, _, _, _, dir := newTestSettingsHandler(t)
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
	h1, settingsRepo1, agentRepo1, alertSvc1, cipher1, _ := newTestSettingsHandler(t)
	ctx := context.Background()

	_ = settingsRepo1.Set(ctx, "instance_name", "MonHub", 1700000000)
	_ = settingsRepo1.Set(ctx, "ui_accent", "emerald", 1700000000)
	_ = settingsRepo1.Set(ctx, "admin_totp_secret", "SHOULD_NOT_EXPORT", 1700000000)

	tokenHash := service.HashToken("mnt_test_token_1234567890")
	agentID := "agent-srv-01"
	if err := agentRepo1.Create(ctx, domain.Agent{
		ID:           agentID,
		Name:         "Serveur Prod",
		TokenHash:    tokenHash,
		TokenPrefix:  "mnt_test_tok…",
		Hostname:     "prod-01",
		OS:           "Debian 12",
		Arch:         "amd64",
		CPUCores:     8,
		MemTotal:     16 << 30,
		Capabilities: []string{"docker"},
		Status:       "online",
		CreatedAt:    1700000000,
		UpdatedAt:    1700000000,
	}); err != nil {
		t.Fatalf("Create agent: %v", err)
	}

	if _, err := alertSvc1.CreateRule(ctx, nil, "cpu_pct", "gt", 85, 60); err != nil {
		t.Fatalf("CreateRule global: %v", err)
	}
	if _, err := alertSvc1.CreateRule(ctx, &agentID, "disk_used_pct", "gt", 90, 120); err != nil {
		t.Fatalf("CreateRule agent: %v", err)
	}
	gotifySecretEnc, err := cipher1.Encrypt("ch-gotify", "super-gotify-token-42")
	if err != nil {
		t.Fatalf("Encrypt gotify secret: %v", err)
	}
	if err := settingsRepo1.SaveChannel(ctx, domain.NotificationChannel{
		ID:        "ch-gotify",
		Kind:      "gotify",
		Name:      "Mon Gotify",
		Enabled:   true,
		Config:    `{"url":"https://gotify.example.com","priority":5}`,
		HasSecret: true,
		Events:    []string{"alert.triggered"},
		CreatedAt: 1700000000,
		UpdatedAt: 1700000000,
	}, gotifySecretEnc); err != nil {
		t.Fatalf("SaveChannel: %v", err)
	}

	// Password too short must be rejected
	shortReq := httptest.NewRequest(http.MethodPost, "/api/v1/settings/export", strings.NewReader(`{"password":"short"}`))
	shortRec := httptest.NewRecorder()
	h1.ExportConfig(shortRec, shortReq)
	if shortRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for short password, got %d", shortRec.Code)
	}

	backupPwd := "MotDePasseSuperSolide!2026"
	expBody, _ := json.Marshal(map[string]string{"password": backupPwd})
	expReq := httptest.NewRequest(http.MethodPost, "/api/v1/settings/export", bytes.NewReader(expBody))
	expRec := httptest.NewRecorder()
	h1.ExportConfig(expRec, expReq)
	if expRec.Code != http.StatusOK {
		t.Fatalf("export status %d: %s", expRec.Code, expRec.Body.String())
	}
	// Ciphertext must not contain plaintext secrets or settings
	rawExport := expRec.Body.String()
	if strings.Contains(rawExport, "SHOULD_NOT_EXPORT") || strings.Contains(rawExport, "Serveur Prod") || strings.Contains(rawExport, "super-gotify-token-42") {
		t.Fatalf("export was not encrypted properly")
	}

	var env encryptedBackupEnvelope
	if err := json.Unmarshal(expRec.Body.Bytes(), &env); err != nil {
		t.Fatalf("unmarshal envelope: %v", err)
	}
	if env.Format != backupEnvelopeFormat || env.KDF != backupKDFName || env.Cipher != backupCipherName {
		t.Fatalf("unexpected envelope header: %+v", env)
	}

	// Wrong password must fail
	h2, settingsRepo2, agentRepo2, alertSvc2, cipher2, _ := newTestSettingsHandler(t)
	wrongBody, _ := json.Marshal(map[string]any{"password": "MauvaisMotDePasse!", "backup": &env})
	wrongReq := httptest.NewRequest(http.MethodPost, "/api/v1/settings/import", bytes.NewReader(wrongBody))
	wrongRec := httptest.NewRecorder()
	h2.ImportConfig(wrongRec, wrongReq)
	if wrongRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on wrong password, got %d", wrongRec.Code)
	}

	// Valid password into a fresh Hub instance (with a different SecretCipher key!)
	impBody, _ := json.Marshal(map[string]any{"password": backupPwd, "backup": &env})
	impReq := httptest.NewRequest(http.MethodPost, "/api/v1/settings/import", bytes.NewReader(impBody))
	impRec := httptest.NewRecorder()
	h2.ImportConfig(impRec, impReq)
	if impRec.Code != http.StatusOK {
		t.Fatalf("import status %d: %s", impRec.Code, impRec.Body.String())
	}

	var res struct {
		OK                 bool `json:"ok"`
		SettingsImported   int  `json:"settings_imported"`
		AgentsImported     int  `json:"agents_imported"`
		AgentsSkipped      int  `json:"agents_skipped"`
		RulesImported      int  `json:"rules_imported"`
		RulesSkipped       int  `json:"rules_skipped"`
		ChannelsImported   int  `json:"channels_imported"`
		ChannelsNeedSecret int  `json:"channels_need_secret"`
	}
	if err := json.Unmarshal(impRec.Body.Bytes(), &res); err != nil {
		t.Fatalf("decode import resp: %v", err)
	}
	if !res.OK || res.SettingsImported != 2 || res.AgentsImported != 1 || res.AgentsSkipped != 0 || res.RulesImported != 2 || res.RulesSkipped != 0 || res.ChannelsImported != 1 || res.ChannelsNeedSecret != 0 {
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

	ag2, err := agentRepo2.GetByTokenHash(ctx, tokenHash)
	if err != nil || ag2 == nil {
		t.Fatalf("imported agent not found by token_hash: %v", err)
	}
	if ag2.ID != agentID || ag2.Name != "Serveur Prod" || ag2.Status != "offline" {
		t.Fatalf("unexpected imported agent: %+v", ag2)
	}

	// Gotify secret must be restored and re-encrypted with destination Hub's cipher
	ch2, err := settingsRepo2.GetChannelWithSecret(ctx, "ch-gotify")
	if err != nil || ch2 == nil {
		t.Fatalf("imported channel not found: %v", err)
	}
	if !ch2.Channel.Enabled || !ch2.Channel.HasSecret {
		t.Fatalf("expected restored gotify channel to stay enabled with secret: %+v", ch2.Channel)
	}
	decryptedSecret, err := cipher2.Decrypt("ch-gotify", ch2.SecretEnc)
	if err != nil || decryptedSecret != "super-gotify-token-42" {
		t.Fatalf("restored channel secret mismatch: %q (err=%v)", decryptedSecret, err)
	}

	rules2, err := alertSvc2.ListRules(ctx)
	if err != nil {
		t.Fatalf("ListRules: %v", err)
	}
	if len(rules2) != 2 {
		t.Fatalf("unexpected imported rules count: %+v", rules2)
	}

	// Re-importing the same config should skip the already-existing agent without error
	impReq2 := httptest.NewRequest(http.MethodPost, "/api/v1/settings/import", bytes.NewReader(impBody))
	impRec2 := httptest.NewRecorder()
	h2.ImportConfig(impRec2, impReq2)
	if impRec2.Code != http.StatusOK {
		t.Fatalf("re-import status %d: %s", impRec2.Code, impRec2.Body.String())
	}
	var res2 struct {
		AgentsImported int `json:"agents_imported"`
		AgentsSkipped  int `json:"agents_skipped"`
	}
	_ = json.Unmarshal(impRec2.Body.Bytes(), &res2)
	if res2.AgentsImported != 0 || res2.AgentsSkipped != 1 {
		t.Fatalf("expected duplicate agent to be skipped, got %+v", res2)
	}
}

func TestImportConfigResetsWSAgentRateLimiter(t *testing.T) {
	h1, _, agentRepo1, _, _, _ := newTestSettingsHandler(t)
	ctx := context.Background()

	if err := agentRepo1.Create(ctx, domain.Agent{
		ID:          "agent-rl-01",
		Name:        "Serveur RL",
		TokenHash:   service.HashToken("mnt_rl_token_1234567890"),
		TokenPrefix: "mnt_rl_token…",
		Status:      "online",
		CreatedAt:   1700000000,
		UpdatedAt:   1700000000,
	}); err != nil {
		t.Fatalf("Create agent: %v", err)
	}

	backupPwd := "MotDePasseSuperSolide!2026"
	expBody, _ := json.Marshal(map[string]string{"password": backupPwd})
	expReq := httptest.NewRequest(http.MethodPost, "/api/v1/settings/export", bytes.NewReader(expBody))
	expRec := httptest.NewRecorder()
	h1.ExportConfig(expRec, expReq)
	if expRec.Code != http.StatusOK {
		t.Fatalf("export status %d: %s", expRec.Code, expRec.Body.String())
	}
	var env encryptedBackupEnvelope
	if err := json.Unmarshal(expRec.Body.Bytes(), &env); err != nil {
		t.Fatalf("unmarshal env: %v", err)
	}

	h2, _, _, _, _, _ := newTestSettingsHandler(t)
	wsH := NewWSAgentHandler(nil, nil, nil, hubstate.NewRegistry(), &config.Config{}, nil)
	h2.SetOnAgentsImported(wsH.ResetRateLimiter)

	// Simulate an existing agent hitting the fresh Hub 10 times before restore -> IP banned
	for i := 0; i < 10; i++ {
		wsH.limiter.fail("10.0.0.42")
	}
	if wsH.limiter.allow("10.0.0.42") {
		t.Fatalf("expected IP to be rate-limited before import")
	}

	impBody, _ := json.Marshal(map[string]any{"password": backupPwd, "backup": &env})
	impReq := httptest.NewRequest(http.MethodPost, "/api/v1/settings/import", bytes.NewReader(impBody))
	impRec := httptest.NewRecorder()
	h2.ImportConfig(impRec, impReq)
	if impRec.Code != http.StatusOK {
		t.Fatalf("import status %d: %s", impRec.Code, impRec.Body.String())
	}

	if !wsH.limiter.allow("10.0.0.42") {
		t.Fatalf("expected WS agent rate limiter to be reset after importing agents")
	}
}

func TestSettingsGetAndExportFilterTOTPLastStep(t *testing.T) {
	h, settingsRepo, _, _, _, _ := newTestSettingsHandler(t)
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

	expReq := httptest.NewRequest(http.MethodPost, "/api/v1/settings/export", strings.NewReader(`{"password":"TestPassword123!"}`))
	expRec := httptest.NewRecorder()
	h.ExportConfig(expRec, expReq)
	if expRec.Code != http.StatusOK {
		t.Fatalf("export status %d", expRec.Code)
	}
	var env encryptedBackupEnvelope
	if err := json.Unmarshal(expRec.Body.Bytes(), &env); err != nil {
		t.Fatalf("unmarshal env: %v", err)
	}
	plain, err := decryptBackupPayload(&env, "TestPassword123!")
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	if strings.Contains(string(plain), "admin_totp_last_step") {
		t.Fatalf("ExportConfig leaked admin_totp_last_step")
	}
}

func TestBackupDBConcurrentReturns429(t *testing.T) {
	h, _, _, _, _, _ := newTestSettingsHandler(t)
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
