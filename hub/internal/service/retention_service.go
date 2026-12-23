package service

import (
	"context"
	"log/slog"
	"time"

	"moenito/hub/internal/repository"
)

type RetentionService struct {
	metrics      *repository.MetricsRepo
	sessions     *repository.SessionRepo
	osJobs       *repository.OSJobRepo
	alerts       *AlertService
	retentionRaw time.Duration
	retention5m  time.Duration
	retention1h  time.Duration
	log          *slog.Logger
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
	if s.osJobs != nil {
		_ = s.osJobs.PurgeOlderThan(ctx, now-30*86400)
	}
}
