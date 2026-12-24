package service

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"moenito/hub/internal/db"
	"moenito/hub/internal/domain"
	"moenito/hub/internal/repository"
)

func TestRetentionRunOncePurgesExpiredSessions(t *testing.T) {
	dir := t.TempDir()
	sqlDB, err := db.Open(filepath.Join(dir, "moenito.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.Migrate(sqlDB); err != nil {
		t.Fatalf("db.Migrate: %v", err)
	}

	ctx := context.Background()
	userRepo := repository.NewUserRepo(sqlDB)
	sessionRepo := repository.NewSessionRepo(sqlDB)
	metricsRepo := repository.NewMetricsRepo(sqlDB)
	osJobRepo := repository.NewOSJobRepo(sqlDB)

	now := time.Now().Unix()
	if _, err := userRepo.CreateAdmin(ctx, "admin", "hash", now); err != nil {
		t.Fatalf("CreateAdmin: %v", err)
	}

	expiredHash := HashToken("expired-session-token")
	validHash := HashToken("valid-session-token")
	if err := sessionRepo.Create(ctx, domain.Session{
		TokenHash:  expiredHash,
		UserID:     1,
		ExpiresAt:  now - 3600,
		LastSeenAt: now - 7200,
		CreatedAt:  now - 7200,
	}); err != nil {
		t.Fatalf("create expired session: %v", err)
	}
	if err := sessionRepo.Create(ctx, domain.Session{
		TokenHash:  validHash,
		UserID:     1,
		ExpiresAt:  now + 3600,
		LastSeenAt: now,
		CreatedAt:  now,
	}); err != nil {
		t.Fatalf("create valid session: %v", err)
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ret := NewRetentionService(metricsRepo, sessionRepo, osJobRepo, nil, 24*time.Hour, 7*24*time.Hour, 30*24*time.Hour, logger)
	ret.RunOnce(ctx)

	if s, _ := sessionRepo.Get(ctx, expiredHash); s != nil {
		t.Fatalf("expected expired session to be purged")
	}
	if s, _ := sessionRepo.Get(ctx, validHash); s == nil {
		t.Fatalf("expected valid session to remain")
	}

	// Auto backup creates daily file and rotates keeping at most 2
	bdir := filepath.Join(dir, "backups")
	ret.SetAutoBackup(sqlDB, bdir, 2)
	ret.RunAutoBackupIfDue(ctx, time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC))
	ret.RunAutoBackupIfDue(ctx, time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC))
	ret.RunAutoBackupIfDue(ctx, time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC))

	entries, err := os.ReadDir(bdir)
	if err != nil {
		t.Fatalf("readdir backups: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected 2 rotated backups, got %d", len(entries))
	}
}
