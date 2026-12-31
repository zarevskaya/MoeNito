package service

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"moenito/hub/internal/db"
	"moenito/hub/internal/domain"
	"moenito/hub/internal/repository"
	"moenito/hub/internal/service/notifiers"
	"moenito/shared/model"
)

func TestSMTPConfigValidationSecurity(t *testing.T) {
	// Valide
	rcpts, err := notifiers.ValidateSMTPConfig(notifiers.ChannelConfig{
		SMTPHost: "smtp.example.com",
		SMTPPort: 587,
		SMTPFrom: "MoeNito <alerts@example.com>",
		SMTPTo:   "admin@example.com, ops@example.com",
		SMTPTLS:  "starttls",
	})
	if err != nil || len(rcpts) != 2 {
		t.Fatalf("expected valid SMTP config, got rcpts=%v err=%v", rcpts, err)
	}

	// Rejet CRLF injection dans SMTPFrom
	if _, err := notifiers.ValidateSMTPConfig(notifiers.ChannelConfig{
		SMTPHost: "smtp.example.com",
		SMTPPort: 587,
		SMTPFrom: "alerts@example.com\r\nBcc: evil@attacker.tld",
		SMTPTo:   "admin@example.com",
	}); err == nil {
		t.Fatal("expected CRLF in smtp_from to be rejected")
	}

	// Rejet CRLF injection dans SMTPTo
	if _, err := notifiers.ValidateSMTPConfig(notifiers.ChannelConfig{
		SMTPHost: "smtp.example.com",
		SMTPPort: 587,
		SMTPFrom: "alerts@example.com",
		SMTPTo:   "admin@example.com\nCc: evil@attacker.tld",
	}); err == nil {
		t.Fatal("expected CRLF in smtp_to to be rejected")
	}

	// Rejet port invalide
	if _, err := notifiers.ValidateSMTPConfig(notifiers.ChannelConfig{
		SMTPHost: "smtp.example.com",
		SMTPPort: 70000,
		SMTPFrom: "alerts@example.com",
		SMTPTo:   "admin@example.com",
	}); err == nil {
		t.Fatal("expected invalid SMTP port to be rejected")
	}
}

func TestScheduledMaintenanceWindowsAndAlertSuppression(t *testing.T) {
	ctx := context.Background()
	sqlDB, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	if err := db.Migrate(sqlDB); err != nil {
		t.Fatal(err)
	}

	agentRepo := repository.NewAgentRepo(sqlDB)
	alertRepo := repository.NewAlertRepo(sqlDB)
	maintRepo := repository.NewMaintenanceRepo(sqlDB)
	maintSvc := NewMaintenanceService(maintRepo)
	alertSvc := NewAlertService(alertRepo, agentRepo, nil)
	alertSvc.SetMaintenance(maintSvc)

	now := time.Date(2026, 12, 31, 1, 30, 0, 0, time.UTC) // Jeudi 01:30 UTC (Weekday=4)
	ag := domain.Agent{
		ID:          "ag-maint-1",
		Name:        "BackupSrv",
		TokenHash:   "hash-m1",
		TokenPrefix: "mnt_m1",
		Status:      "online",
		Tags:        []string{"backup"},
		CreatedAt:   now.Unix(),
		UpdatedAt:   now.Unix(),
	}
	if err := agentRepo.Create(ctx, ag); err != nil {
		t.Fatal(err)
	}
	if err := agentRepo.UpdateProfile(ctx, ag.ID, nil, nil, &ag.Tags, nil, now.Unix()); err != nil {
		t.Fatal(err)
	}

	// Fenêtre à cheval sur minuit : Mercredi (3) 23:00 -> 02:00 UTC => actif le jeudi à 01:30 UTC !
	if _, err := maintSvc.Create(ctx, "Nightly Backup", nil, "backup", "3", "23:00", "02:00", "UTC"); err != nil {
		t.Fatalf("create overnight maintenance window: %v", err)
	}

	if !maintSvc.IsAgentInMaintenance(ctx, ag.ID, ag.Tags, now.Unix()) {
		t.Fatal("expected overnight maintenance window to be active on Thursday 01:30 UTC")
	}

	// Règle CPU > 80%
	if _, err := alertSvc.CreateRuleFull(ctx, &ag.ID, nil, "", "cpu_pct", "gt", 80, 0, "warning"); err != nil {
		t.Fatal(err)
	}

	// Pendant la maintenance => AUCUNE alerte ne doit être créée
	alertSvc.EvaluateMetrics(ctx, ag, model.SystemMetrics{CPUPct: 95}, nil, nil, now.Unix())
	events, _ := alertSvc.ListEvents(ctx, 10)
	if len(events) != 0 {
		t.Fatalf("expected 0 alerts during scheduled maintenance, got %d", len(events))
	}

	// En dehors de la maintenance (Jeudi 02:30 UTC) => l'alerte DOIT se déclencher
	after := time.Date(2026, 12, 31, 2, 30, 0, 0, time.UTC)
	alertSvc.EvaluateMetrics(ctx, ag, model.SystemMetrics{CPUPct: 95}, nil, nil, after.Unix())
	events, _ = alertSvc.ListEvents(ctx, 10)
	if len(events) != 1 {
		t.Fatalf("expected 1 alert after maintenance window ended, got %d", len(events))
	}
}
