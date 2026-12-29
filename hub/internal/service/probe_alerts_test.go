package service

import (
	"context"
	"path/filepath"
	"testing"

	"moenito/hub/internal/db"
	"moenito/hub/internal/domain"
	"moenito/hub/internal/repository"
	"moenito/shared/model"
)

func TestProbeAlertRulesLifecycle(t *testing.T) {
	ctx := context.Background()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()
	if err := db.Migrate(conn); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	agentRepo := repository.NewAgentRepo(conn)
	alertRepo := repository.NewAlertRepo(conn)
	probeRepo := repository.NewProbeRepo(conn)
	alertSvc := NewAlertService(alertRepo, agentRepo, nil)
	alertSvc.SetProbes(probeRepo)

	probe := domain.HTTPProbe{
		ID:             "probe-nextcloud",
		Name:           "Nextcloud",
		URL:            "https://cloud.example.com",
		IntervalSec:    60,
		TimeoutSec:     10,
		ExpectedStatus: 200,
		TLSWarnDays:    14,
		Enabled:        true,
		LastStatus:     "up",
		CreatedAt:      1000,
		UpdatedAt:      1000,
	}
	if err := probeRepo.Create(ctx, probe); err != nil {
		t.Fatalf("create probe: %v", err)
	}

	// 1. Validation d'un probe_id inexistant
	missingID := "probe-unknown"
	if _, err := alertSvc.CreateRuleFull(ctx, nil, &missingID, "", "probe_down", "gt", 0, 60, "critical"); err == nil {
		t.Fatalf("expected error for unknown probe_id")
	}

	// 2. ImportRule avec probe_id absent doit être ignoré proprement sans erreur FK
	imported, err := alertSvc.ImportRule(ctx, domain.AlertRule{
		ID:         "imp-1",
		ProbeID:    &missingID,
		Metric:     "probe_down",
		Operator:   "gt",
		Threshold:  0,
		ForSeconds: 60,
		Enabled:    true,
	})
	if err != nil || imported {
		t.Fatalf("expected ImportRule with missing probe to return (false, nil), got (%v, %v)", imported, err)
	}

	// 3. Règle probe_down avec for_seconds=60
	pid := probe.ID
	downRule, err := alertSvc.CreateRuleFull(ctx, nil, &pid, "", "probe_down", "gt", 0, 60, "critical")
	if err != nil {
		t.Fatalf("create down rule: %v", err)
	}

	handledDown, handledTLS := alertSvc.EvaluateProbeCheck(ctx, probe, false, 503, 120, "HTTP 503", 0, 1000)
	if !handledDown || handledTLS {
		t.Fatalf("expected handledDown=true, handledTLS=false, got (%v, %v)", handledDown, handledTLS)
	}
	events, _, _, err := alertRepo.ListEventsFiltered(ctx, repository.AlertEventFilter{Limit: 10})
	if err != nil || len(events) != 0 {
		t.Fatalf("expected 0 events before for_seconds elapses, got %d (err=%v)", len(events), err)
	}

	// Après 60s : déclenchement enregistré dans alert_events avec nom de la sonde
	alertSvc.EvaluateProbeCheck(ctx, probe, false, 503, 120, "HTTP 503", 0, 1060)
	events, _, _, err = alertRepo.ListEventsFiltered(ctx, repository.AlertEventFilter{Limit: 10})
	if err != nil || len(events) != 1 {
		t.Fatalf("expected 1 firing event, got %d (err=%v)", len(events), err)
	}
	if events[0].State != "firing" || events[0].AgentName != "Nextcloud" || events[0].ProbeID == nil || *events[0].ProbeID != probe.ID {
		t.Fatalf("unexpected event payload: %+v", events[0])
	}

	// Pas de doublon au check suivant
	alertSvc.EvaluateProbeCheck(ctx, probe, false, 503, 120, "HTTP 503", 0, 1120)
	events, _, _, _ = alertRepo.ListEventsFiltered(ctx, repository.AlertEventFilter{Limit: 10})
	if len(events) != 1 {
		t.Fatalf("expected no duplicate event, got %d", len(events))
	}

	// Retour en ligne -> résolution automatique
	alertSvc.EvaluateProbeCheck(ctx, probe, true, 200, 45, "", 0, 1180)
	events, _, _, _ = alertRepo.ListEventsFiltered(ctx, repository.AlertEventFilter{Limit: 10})
	if len(events) != 1 || events[0].State != "resolved" {
		t.Fatalf("expected resolved event, got %+v", events)
	}

	// 4. Mise en pause doit nettoyer breachSince["probe:<ruleID>:<probeID>"] et muter le fallback
	alertSvc.EvaluateProbeCheck(ctx, probe, false, 503, 100, "HTTP 503", 0, 2000)
	if err := alertSvc.ToggleRule(ctx, downRule.ID, false); err != nil {
		t.Fatalf("toggle rule off: %v", err)
	}
	alertSvc.mu.Lock()
	_, stillPresent := alertSvc.breachSince["probe:"+downRule.ID+":"+probe.ID]
	alertSvc.mu.Unlock()
	if stillPresent {
		t.Fatalf("expected clearRuleBreach to remove probe breach key")
	}
	handledDown, _ = alertSvc.EvaluateProbeCheck(ctx, probe, false, 503, 100, "HTTP 503", 0, 2100)
	if !handledDown {
		t.Fatalf("expected paused probe_down rule to still mute default fallback")
	}

	// 5. Règle probe_latency_ms (> 500ms) et probe_tls_expiry (<= 14j)
	if _, err := alertSvc.CreateRuleFull(ctx, nil, nil, "", "probe_latency_ms", "gt", 500, 0, "warning"); err != nil {
		t.Fatalf("create latency rule: %v", err)
	}
	if _, err := alertSvc.CreateRuleFull(ctx, nil, nil, "", "probe_tls_expiry", "lte", 14, 0, "auto"); err != nil {
		t.Fatalf("create tls rule: %v", err)
	}
	_, handledTLS = alertSvc.EvaluateProbeCheck(ctx, probe, true, 200, 750, "", 3000+5*86400, 3000)
	if !handledTLS {
		t.Fatalf("expected handledTLS=true")
	}
	events, _, counts, err := alertRepo.ListEventsFiltered(ctx, repository.AlertEventFilter{Limit: 10})
	if err != nil || counts.Firing != 2 {
		t.Fatalf("expected 2 firing events (latency + tls), got firing=%d (total=%d, err=%v)", counts.Firing, len(events), err)
	}
}

func TestSQLiteReadOnlyPoolAndLatestSystemBatch(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "moenito.db")

	writeDB, err := db.Open(dbPath)
	if err != nil {
		t.Fatalf("open write db: %v", err)
	}
	defer writeDB.Close()
	if err := db.Migrate(writeDB); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	readDB, err := db.OpenReadOnly(dbPath)
	if err != nil || readDB == nil {
		t.Fatalf("open read-only db: %v", err)
	}
	defer readDB.Close()

	agentRepo := repository.NewAgentRepo(writeDB)
	agentRepo.SetReadDB(readDB)
	metricsRepo := repository.NewMetricsRepo(writeDB)
	metricsRepo.SetReadDB(readDB)

	for _, id := range []string{"ag-1", "ag-2"} {
		if err := agentRepo.Create(ctx, domain.Agent{
			ID:           id,
			Name:         id,
			TokenHash:    "hash-" + id,
			TokenPrefix:  "mnt_1234",
			Capabilities: []string{},
			Status:       "online",
			CreatedAt:    1000,
			UpdatedAt:    1000,
		}); err != nil {
			t.Fatalf("create agent %s: %v", id, err)
		}
	}

	if err := metricsRepo.InsertRaw(ctx, "ag-1", 1000, model.SystemMetrics{CPUPct: 12.5}, nil); err != nil {
		t.Fatalf("insert raw: %v", err)
	}
	if err := metricsRepo.InsertRaw(ctx, "ag-1", 1010, model.SystemMetrics{CPUPct: 42.0}, nil); err != nil {
		t.Fatalf("insert raw: %v", err)
	}
	if err := metricsRepo.InsertRaw(ctx, "ag-2", 1005, model.SystemMetrics{CPUPct: 88.5}, nil); err != nil {
		t.Fatalf("insert raw: %v", err)
	}

	snaps, err := metricsRepo.LatestSystemBatch(ctx, []string{"ag-1", "ag-2"})
	if err != nil {
		t.Fatalf("LatestSystemBatch: %v", err)
	}
	if snaps["ag-1"].Metrics == nil || snaps["ag-1"].Metrics.CPUPct != 42.0 {
		t.Fatalf("expected ag-1 latest CPU=42.0, got %+v", snaps["ag-1"].Metrics)
	}
	if snaps["ag-2"].Metrics == nil || snaps["ag-2"].Metrics.CPUPct != 88.5 {
		t.Fatalf("expected ag-2 latest CPU=88.5, got %+v", snaps["ag-2"].Metrics)
	}
}
