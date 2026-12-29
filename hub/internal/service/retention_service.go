package service

import (
	"context"
	"database/sql"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"moenito/hub/internal/repository"
)

type RetentionService struct {
	metrics      *repository.MetricsRepo
	sessions     *repository.SessionRepo
	osJobs       *repository.OSJobRepo
	connEvents   *repository.ConnEventRepo
	alerts       *AlertService
	probes       *ProbeService
	db           *sql.DB
	backupDir    string
	backupKeep   int
	retentionRaw time.Duration
	retention5m  time.Duration
	retention1h  time.Duration
	log          *slog.Logger
}

// SetConnEvents active la purge automatique des événements de connexion (> 30 jours).
func (s *RetentionService) SetConnEvents(repo *repository.ConnEventRepo) {
	s.connEvents = repo
}

// SetProbes active la purge automatique de l'historique des sondes HTTP (> 30 jours).
func (s *RetentionService) SetProbes(svc *ProbeService) {
	s.probes = svc
}

// SetAutoBackup active les sauvegardes SQLite automatiques quotidiennes avec rotation.
func (s *RetentionService) SetAutoBackup(db *sql.DB, dir string, keep int) {
	if keep <= 0 {
		keep = 7
	}
	s.db = db
	s.backupDir = strings.TrimSpace(dir)
	s.backupKeep = keep
}

func NewRetentionService(
	metrics *repository.MetricsRepo,
	sessions *repository.SessionRepo,
	osJobs *repository.OSJobRepo,
	alerts *AlertService,
	retentionRaw, retention5m, retention1h time.Duration,
	log *slog.Logger,
) *RetentionService {
	return &RetentionService{
		metrics:      metrics,
		sessions:     sessions,
		osJobs:       osJobs,
		alerts:       alerts,
		retentionRaw: retentionRaw,
		retention5m:  retention5m,
		retention1h:  retention1h,
		log:          log,
	}
}

// Run exécute périodiquement le downsampling/purge (toutes les 5 min) et la vérification offline (toutes les 30 s).
func (s *RetentionService) Run(ctx context.Context) {
	downsampleTicker := time.NewTicker(5 * time.Minute)
	offlineTicker := time.NewTicker(30 * time.Second)
	defer downsampleTicker.Stop()
	defer offlineTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-downsampleTicker.C:
			s.RunOnce(ctx)
		case <-offlineTicker.C:
			if s.alerts != nil {
				s.alerts.CheckOfflineRules(ctx)
			}
		}
	}
}

func (s *RetentionService) RunOnce(ctx context.Context) {
	now := time.Now().Unix()
	rawCut := now - int64(s.retentionRaw.Seconds())
	fiveCut := now - int64(s.retention5m.Seconds())
	hourCut := now - int64(s.retention1h.Seconds())
	if err := s.metrics.DownsampleAndPurge(ctx, now, rawCut, fiveCut, hourCut); err != nil {
		s.log.Warn("retention downsample failed", "error", err)
	}
	if s.sessions != nil {
		_ = s.sessions.PurgeExpired(ctx, now)
	}
	if s.connEvents != nil {
		_ = s.connEvents.PurgeBefore(ctx, now-30*24*3600)
	}
	if s.osJobs != nil {
		_ = s.osJobs.PurgeOlderThan(ctx, now-30*86400)
	}
	if s.alerts != nil {
		_ = s.alerts.PurgeOldResolvedEvents(ctx, now-90*86400)
	}
	if s.probes != nil {
		_ = s.probes.PurgeOldChecks(ctx, now-30*86400)
	}
	s.RunAutoBackupIfDue(ctx, time.Unix(now, 0))
}

// RunAutoBackupIfDue crée une sauvegarde SQLite quotidienne dans backupDir (si absente pour le jour)
// et ne conserve que les N plus récentes.
func (s *RetentionService) RunAutoBackupIfDue(ctx context.Context, now time.Time) {
	if s.db == nil || s.backupDir == "" {
		return
	}
	targetName := "moenito-auto-" + now.UTC().Format("2006-01-02") + ".db"
	targetPath := filepath.Join(s.backupDir, targetName)
	if _, err := os.Stat(targetPath); err == nil {
		return // déjà créée aujourd'hui
	}
	if err := os.MkdirAll(s.backupDir, 0o750); err != nil {
		s.log.Warn("auto backup mkdir failed", "dir", s.backupDir, "error", err)
		return
	}
	tmpPath := targetPath + ".tmp"
	_ = os.Remove(tmpPath)
	if _, err := s.db.ExecContext(ctx, `VACUUM INTO ?`, tmpPath); err != nil {
		_ = os.Remove(tmpPath)
		s.log.Warn("auto backup vacuum failed", "error", err)
		return
	}
	_ = os.Chmod(tmpPath, 0o600)
	if err := os.Rename(tmpPath, targetPath); err != nil {
		_ = os.Remove(tmpPath)
		s.log.Warn("auto backup rename failed", "error", err)
		return
	}
	s.log.Info("automatic sqlite backup created", "path", targetPath)

	entries, err := os.ReadDir(s.backupDir)
	if err != nil {
		return
	}
	var backups []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(e.Name(), "moenito-auto-") && strings.HasSuffix(e.Name(), ".db") {
			backups = append(backups, e.Name())
		}
	}
	sort.Strings(backups)
	keep := s.backupKeep
	if keep <= 0 {
		keep = 7
	}
	for len(backups) > keep {
		_ = os.Remove(filepath.Join(s.backupDir, backups[0]))
		backups = backups[1:]
	}
}
