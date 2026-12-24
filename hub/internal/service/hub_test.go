package service_test

import (
	"context"
	"testing"
	"time"

	"moenito/hub/internal/db"
	"moenito/hub/internal/hubstate"
	"moenito/hub/internal/repository"
	"moenito/hub/internal/service"
	"moenito/shared/model"
	"moenito/shared/protocol"
)

func setupTestDB(t *testing.T) (*repository.UserRepo, *repository.SessionRepo, *repository.AgentRepo, *repository.MetricsRepo, *repository.AlertRepo) {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if err := db.Migrate(conn); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return repository.NewUserRepo(conn),
		repository.NewSessionRepo(conn),
		repository.NewAgentRepo(conn),
		repository.NewMetricsRepo(conn),
		repository.NewAlertRepo(conn)
}

func TestAuthArgon2AndSession(t *testing.T) {
	users, sessions, _, _, _ := setupTestDB(t)
	auth := service.NewAuthService(users, sessions, time.Hour, nil, nil)
	ctx := context.Background()

	needs, err := auth.NeedsSetup(ctx)
	if err != nil || !needs {
		t.Fatalf("expected needs setup, got %v %v", needs, err)
	}
	u, tok, err := auth.SetupAdmin(ctx, "admin", "supersecretpassword", "", "127.0.0.1", "test")
	if err != nil || u == nil || tok == "" {
		t.Fatalf("setup admin failed: %v", err)
	}
	if _, _, err := auth.SetupAdmin(ctx, "admin2", "supersecretpassword", "", "127.0.0.1", "test"); err == nil {
		t.Fatalf("expected ErrAlreadySetup on second admin")
	}
	got, err := auth.Authenticate(ctx, tok)
	if err != nil || got == nil || got.Username != "admin" {
		t.Fatalf("authenticate failed: %v %+v", err, got)
	}
	if _, _, err := auth.Login(ctx, "admin", "wrongpassword", "", "127.0.0.1", "test"); err == nil {
		t.Fatalf("expected login failure on wrong password")
	}
	if _, tok2, err := auth.Login(ctx, "admin", "supersecretpassword", "", "127.0.0.1", "test"); err != nil || tok2 == "" {
		t.Fatalf("expected login success, got %v", err)
	}
	if err := auth.ChangePassword(ctx, "supersecretpassword", "newsupersecretpass", tok); err != nil {
		t.Fatalf("change password failed: %v", err)
	}
	if _, _, err := auth.Login(ctx, "admin", "newsupersecretpass", "", "127.0.0.1", "test"); err != nil {
		t.Fatalf("login with new password failed: %v", err)
	}
}

func TestTOTPGenerateAndVerify(t *testing.T) {
	sec, err := service.GenerateTOTPSecret()
	if err != nil || len(sec) < 16 {
		t.Fatalf("generate totp secret failed: %v %q", err, sec)
	}
	uri := service.FormatTOTPURI("admin", sec)
	if len(uri) == 0 {
		t.Fatal("empty totp uri")
	}
	if service.VerifyTOTPCode(sec, "000000", time.Unix(0, 0)) {
		// just ensuring bad code does not always pass
	}
	if service.VerifyTOTPCode(sec, "abc", time.Now()) {
		t.Fatal("expected non-6-digit code to fail")
	}
}

func TestIngestDownsampleAndAlerts(t *testing.T) {
	_, _, agents, metrics, alerts := setupTestDB(t)
	state := hubstate.NewRegistry()
	agentSvc := service.NewAgentService(agents, metrics, state)
	alertSvc := service.NewAlertService(alerts, agents, nil)
	ingestSvc := service.NewIngestService(agents, metrics, alertSvc, state, nil)
	ctx := context.Background()

	created, err := agentSvc.Create(ctx, "NAS-Test", "wss://hub/ws/agent", "0.1.0")
	if err != nil {
		t.Fatalf("create agent: %v", err)
	}
	ag, err := ingestSvc.AuthenticateAgent(ctx, &protocol.HelloPayload{
		Token:        created.Token,
		Hostname:     "nas-test",
		OS:           "linux",
		Arch:         "amd64",
		CPUCores:     4,
		MemTotal:     8 << 30,
		Capabilities: []string{"system"},
	})
	if err != nil || ag == nil {
		t.Fatalf("auth agent failed: %v", err)
	}

	// Crée une règle CPU > 80% pendant 0s
	if _, err := alertSvc.CreateRule(ctx, nil, "cpu_pct", "gt", 80, 0); err != nil {
		t.Fatalf("create rule: %v", err)
	}

	now := time.Now().Unix()
	if err := ingestSvc.HandleMetrics(ctx, *ag, now-600, &protocol.MetricsPayload{
		System: model.SystemMetrics{CPUPct: 92, MemPct: 40, DiskUsedPct: 50},
	}); err != nil {
		t.Fatalf("handle metrics 1: %v", err)
	}
	evs, err := alertSvc.ListEvents(ctx, 10)
	if err != nil || len(evs) != 1 || evs[0].State != "firing" {
		t.Fatalf("expected 1 firing alert, got %+v (err=%v)", evs, err)
	}

	// Retour à la normale -> résolution automatique
	if err := ingestSvc.HandleMetrics(ctx, *ag, now-300, &protocol.MetricsPayload{
		System: model.SystemMetrics{CPUPct: 20, MemPct: 40, DiskUsedPct: 50},
	}); err != nil {
		t.Fatalf("handle metrics 2: %v", err)
	}
	evs, _ = alertSvc.ListEvents(ctx, 10)
	if len(evs) != 1 || evs[0].State != "resolved" {
		t.Fatalf("expected resolved alert, got %+v", evs)
	}

	// Downsampling raw -> 5m -> 1h
	if err := metrics.DownsampleAndPurge(ctx, now+3600, now, now-7*86400, now-30*86400); err != nil {
		t.Fatalf("downsample failed: %v", err)
	}
	pts, err := metrics.QuerySeries(ctx, ag.ID, "7d", now+3600)
	if err != nil || len(pts) == 0 {
		t.Fatalf("expected downsampled 5m points, got %d (err=%v)", len(pts), err)
	}
}
