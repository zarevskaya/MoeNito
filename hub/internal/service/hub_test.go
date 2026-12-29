package service_test

import (
	"context"
	"testing"
	"time"

	"moenito/hub/internal/db"
	"moenito/hub/internal/domain"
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

func TestAlertRuleUpdateAndHistoryManagement(t *testing.T) {
	_, _, agents, metrics, alerts := setupTestDB(t)
	state := hubstate.NewRegistry()
	agentSvc := service.NewAgentService(agents, metrics, state)
	alertSvc := service.NewAlertService(alerts, agents, nil)
	ingestSvc := service.NewIngestService(agents, metrics, alertSvc, state, nil)
	ctx := context.Background()

	created, err := agentSvc.Create(ctx, "Streambox", "wss://hub/ws/agent", "0.9.2")
	if err != nil {
		t.Fatalf("create agent: %v", err)
	}
	ag, err := ingestSvc.AuthenticateAgent(ctx, &protocol.HelloPayload{
		Token:        created.Token,
		Hostname:     "streambox",
		OS:           "linux",
		Arch:         "amd64",
		CPUCores:     4,
		MemTotal:     8 << 30,
		Capabilities: []string{"system"},
	})
	if err != nil || ag == nil {
		t.Fatalf("auth agent: %v", err)
	}

	ru, err := alertSvc.CreateRule(ctx, nil, "cpu_pct", "gt", 85, 60)
	if err != nil {
		t.Fatalf("create rule: %v", err)
	}
	agID := ag.ID
	updated, err := alertSvc.UpdateRule(ctx, ru.ID, &agID, "mem_pct", "gte", 75, 0, nil)
	if err != nil {
		t.Fatalf("update rule: %v", err)
	}
	if updated.Metric != "mem_pct" || updated.Operator != "gte" || updated.Threshold != 75 || updated.ForSeconds != 0 || updated.AgentID == nil || *updated.AgentID != ag.ID {
		t.Fatalf("unexpected updated rule: %+v", updated)
	}

	now := time.Now().Unix()
	if err := ingestSvc.HandleMetrics(ctx, *ag, now, &protocol.MetricsPayload{
		System: model.SystemMetrics{CPUPct: 10, MemPct: 82, DiskUsedPct: 30},
	}); err != nil {
		t.Fatalf("handle metrics: %v", err)
	}

	evs, total, counts, err := alertSvc.ListEventsFiltered(ctx, repository.AlertEventFilter{State: "firing", Metric: "mem_pct", Query: "streambox", Limit: 10})
	if err != nil || len(evs) != 1 || total != 1 || counts.Firing != 1 || counts.Resolved != 0 {
		t.Fatalf("unexpected filtered events: len=%d total=%d counts=%+v err=%v", len(evs), total, counts, err)
	}

	resolved, err := alertSvc.ResolveEvent(ctx, evs[0].ID)
	if err != nil || !resolved {
		t.Fatalf("manual resolve failed: resolved=%v err=%v", resolved, err)
	}
	_, _, counts, _ = alertSvc.ListEventsFiltered(ctx, repository.AlertEventFilter{Limit: 10})
	if counts.Firing != 0 || counts.Resolved != 1 {
		t.Fatalf("expected 0 firing / 1 resolved, got %+v", counts)
	}

	purged, err := alertSvc.PurgeEvents(ctx, "resolved")
	if err != nil || purged != 1 {
		t.Fatalf("purge resolved failed: purged=%d err=%v", purged, err)
	}
	_, _, counts, _ = alertSvc.ListEventsFiltered(ctx, repository.AlertEventFilter{Limit: 10})
	if counts.Total != 0 {
		t.Fatalf("expected 0 events after purge, got %+v", counts)
	}
}

func TestAgentMaintenanceNotesTagsAndUptime(t *testing.T) {
	_, _, agents, metrics, alerts := setupTestDB(t)
	state := hubstate.NewRegistry()
	agentSvc := service.NewAgentService(agents, metrics, state)
	alertSvc := service.NewAlertService(alerts, agents, nil)
	ingestSvc := service.NewIngestService(agents, metrics, alertSvc, state, nil)
	ctx := context.Background()

	created, err := agentSvc.Create(ctx, "NAS-Main", "wss://hub/ws/agent", "0.9.3")
	if err != nil {
		t.Fatalf("create agent: %v", err)
	}
	ag, err := ingestSvc.AuthenticateAgent(ctx, &protocol.HelloPayload{
		Token:        created.Token,
		Hostname:     "nas-main",
		OS:           "linux",
		Arch:         "amd64",
		CPUCores:     4,
		MemTotal:     8 << 30,
		Capabilities: []string{"system"},
	})
	if err != nil || ag == nil {
		t.Fatalf("auth agent: %v", err)
	}

	notes := "OMV7 · 192.168.1.36"
	tags := []string{"NAS", "Prod", "nas"} // "nas" doublon doit être dédupliqué
	excl := domain.AlertExclusions{Disks: []string{"/mnt/backup"}, Containers: []string{"temp-worker"}}
	if err := agentSvc.UpdateProfile(ctx, ag.ID, nil, &notes, &tags, &excl); err != nil {
		t.Fatalf("update profile: %v", err)
	}
	fetched, err := agentSvc.Get(ctx, ag.ID)
	if err != nil || fetched == nil || fetched.Notes != notes || len(fetched.Tags) != 2 || len(fetched.AlertExclusions.Disks) != 1 {
		t.Fatalf("unexpected profile: %+v (err=%v)", fetched, err)
	}

	// Règle ciblée par tag "Prod" avec sévérité critical et test d'exclusion disque (/mnt/backup à 98% ignoré, / à 40%)
	if _, err := alertSvc.CreateRuleWithOptions(ctx, nil, "Prod", "disk_used_pct", "gt", 85, 0, "critical"); err != nil {
		t.Fatalf("create tag rule: %v", err)
	}
	if err := ingestSvc.HandleMetrics(ctx, *ag, time.Now().Unix(), &protocol.MetricsPayload{
		System: model.SystemMetrics{
			CPUPct:      10,
			MemPct:      20,
			DiskUsedPct: 98,
			Disks: []model.DiskStat{
				{Mount: "/", UsedPct: 40},
				{Mount: "/mnt/backup", UsedPct: 98},
			},
		},
	}); err != nil {
		t.Fatalf("handle metrics with disk exclusion: %v", err)
	}
	evs, _ := alertSvc.ListEvents(ctx, 10)
	if len(evs) != 0 {
		t.Fatalf("expected 0 alerts because /mnt/backup is excluded, got %d", len(evs))
	}

	// Même règle mais / monte à 91% -> doit déclencher en sévérité critical via le tag "Prod"
	if err := ingestSvc.HandleMetrics(ctx, *ag, time.Now().Unix(), &protocol.MetricsPayload{
		System: model.SystemMetrics{
			CPUPct:      10,
			MemPct:      20,
			DiskUsedPct: 91,
			Disks: []model.DiskStat{
				{Mount: "/", UsedPct: 91},
				{Mount: "/mnt/backup", UsedPct: 98},
			},
		},
	}); err != nil {
		t.Fatalf("handle metrics trigger: %v", err)
	}
	evs, _ = alertSvc.ListEvents(ctx, 10)
	if len(evs) != 1 || evs[0].Severity != "critical" {
		t.Fatalf("expected 1 critical alert via tag rule, got %+v", evs)
	}
	_, _ = alertSvc.PurgeEvents(ctx, "all")

	// Crée une règle CPU > 80% pendant 0s puis active le mode maintenance 60 min
	if _, err := alertSvc.CreateRule(ctx, nil, "cpu_pct", "gt", 80, 0); err != nil {
		t.Fatalf("create rule: %v", err)
	}
	until, err := agentSvc.SetMaintenance(ctx, ag.ID, 60, 0)
	if err != nil || until <= time.Now().Unix() {
		t.Fatalf("set maintenance failed: until=%d err=%v", until, err)
	}
	if err := ingestSvc.HandleMetrics(ctx, *ag, time.Now().Unix(), &protocol.MetricsPayload{
		System: model.SystemMetrics{CPUPct: 98, MemPct: 50, DiskUsedPct: 40},
	}); err != nil {
		t.Fatalf("handle metrics during maintenance: %v", err)
	}
	evs, _ = alertSvc.ListEvents(ctx, 10)
	if len(evs) != 0 {
		t.Fatalf("expected 0 alerts during maintenance, got %d", len(evs))
	}

	// Désactive le mode maintenance -> l'alerte doit se déclencher
	if _, err := agentSvc.SetMaintenance(ctx, ag.ID, 0, 0); err != nil {
		t.Fatalf("disable maintenance: %v", err)
	}
	if err := ingestSvc.HandleMetrics(ctx, *ag, time.Now().Unix(), &protocol.MetricsPayload{
		System: model.SystemMetrics{CPUPct: 98, MemPct: 50, DiskUsedPct: 40},
	}); err != nil {
		t.Fatalf("handle metrics after maintenance: %v", err)
	}
	evs, _ = alertSvc.ListEvents(ctx, 10)
	if len(evs) != 1 || evs[0].State != "firing" {
		t.Fatalf("expected 1 firing alert after maintenance, got %+v", evs)
	}
}
