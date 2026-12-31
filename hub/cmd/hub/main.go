package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"time"

	hubembed "moenito/hub"
	"moenito/hub/internal/config"
	"moenito/hub/internal/db"
	"moenito/hub/internal/handler"
	"moenito/hub/internal/hubstate"
	"moenito/hub/internal/repository"
	"moenito/hub/internal/service"
	"moenito/hub/internal/service/notifiers"
)

var version = "dev"

func main() {
	healthcheck := flag.Bool("healthcheck", false, "run HTTP healthcheck against local hub and exit")
	flag.Parse()

	cfg := config.Load()
	if *healthcheck {
		os.Exit(runHealthcheck(cfg))
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	sqlDB, err := db.Open(cfg.DBPath)
	if err != nil {
		logger.Error("failed to open sqlite", "path", cfg.DBPath, "error", err)
		os.Exit(1)
	}
	defer sqlDB.Close()

	if err := db.Migrate(sqlDB); err != nil {
		logger.Error("database migration failed", "error", err)
		os.Exit(1)
	}

	readDB, err := db.OpenReadOnly(cfg.DBPath)
	if err != nil {
		logger.Warn("failed to open sqlite read-only pool, falling back to single connection", "error", err)
	} else if readDB != nil {
		defer readDB.Close()
	}

	// Repositories
	userRepo := repository.NewUserRepo(sqlDB)
	sessionRepo := repository.NewSessionRepo(sqlDB)
	agentRepo := repository.NewAgentRepo(sqlDB)
	metricsRepo := repository.NewMetricsRepo(sqlDB)
	alertRepo := repository.NewAlertRepo(sqlDB)
	osJobRepo := repository.NewOSJobRepo(sqlDB)
	connEventRepo := repository.NewConnEventRepo(sqlDB)
	probeRepo := repository.NewProbeRepo(sqlDB)
	maintRepo := repository.NewMaintenanceRepo(sqlDB)
	apiTokenRepo := repository.NewAPITokenRepo(sqlDB)
	settingsRepo := repository.NewSettingsRepo(sqlDB)
	if readDB != nil {
		userRepo.SetReadDB(readDB)
		sessionRepo.SetReadDB(readDB)
		agentRepo.SetReadDB(readDB)
		metricsRepo.SetReadDB(readDB)
		alertRepo.SetReadDB(readDB)
		connEventRepo.SetReadDB(readDB)
		probeRepo.SetReadDB(readDB)
		maintRepo.SetReadDB(readDB)
		apiTokenRepo.SetReadDB(readDB)
		settingsRepo.SetReadDB(readDB)
	}

	if err := agentRepo.MarkAllOffline(context.Background()); err != nil {
		logger.Warn("failed to mark agents offline at startup", "error", err)
	}

	// Live state & Event Bus
	state := hubstate.NewRegistry()
	bus := service.NewEventBus(logger)
	notifCipher, err := notifiers.NewSecretCipher(cfg.DataDir, cfg.SecretKey)
	if err != nil {
		logger.Error("failed to init notification cipher", "error", err)
		os.Exit(1)
	}
	chanDispatcher := notifiers.NewChannelDispatcher(settingsRepo, notifCipher, logger)
	bus.Register(notifiers.NewLogNotifier(logger))
	bus.Register(chanDispatcher)

	// Services
	authSvc := service.NewAuthService(userRepo, sessionRepo, cfg.SessionTTL, settingsRepo, notifCipher)
	oidcSvc := service.NewOIDCService(settingsRepo, notifCipher)
	if setupCode, err := authSvc.InitSetupCode(context.Background()); err != nil {
		logger.Warn("failed to init setup code", "error", err)
	} else if setupCode != "" {
		logger.Info("first-time setup code (required to create admin account)", "setup_code", setupCode)
	}
	agentSvc := service.NewAgentService(agentRepo, metricsRepo, state)
	agentSvc.SetConnEvents(connEventRepo)
	osUpdateSvc := service.NewOSUpdateService(osJobRepo, agentRepo, state)
	logsSvc := service.NewLogsService(agentRepo, connEventRepo, state)
	if err := osUpdateSvc.MarkOrphanJobsInterrupted(context.Background()); err != nil {
		logger.Warn("failed to mark orphan os jobs interrupted at startup", "error", err)
	}
	maintSvc := service.NewMaintenanceService(maintRepo)
	alertSvc := service.NewAlertService(alertRepo, agentRepo, bus)
	alertSvc.SetProbes(probeRepo)
	alertSvc.SetMaintenance(maintSvc)
	probeSvc := service.NewProbeService(probeRepo, bus, logger)
	probeSvc.SetAlerts(alertSvc)
	probeSvc.SetCipher(notifCipher)
	ingestSvc := service.NewIngestService(agentRepo, metricsRepo, alertSvc, state, bus)
	ingestSvc.SetConnEvents(connEventRepo)
	retentionSvc := service.NewRetentionService(metricsRepo, sessionRepo, osJobRepo, alertSvc, cfg.RetentionRaw, cfg.Retention5m, cfg.Retention1h, logger)
	retentionSvc.SetConnEvents(connEventRepo)
	retentionSvc.SetProbes(probeSvc)
	if cfg.DataDir != "" {
		retentionSvc.SetAutoBackup(sqlDB, filepath.Join(cfg.DataDir, "backups"), 7)
	}

	webFS, err := hubembed.WebFS()
	if err != nil {
		logger.Warn("embedded web assets unavailable", "error", err)
	}

	settingsH := handler.NewSettingsHandler(settingsRepo, agentRepo, alertSvc, sqlDB, state, cfg, notifCipher, chanDispatcher)
	wsAgentH := handler.NewWSAgentHandler(ingestSvc, osUpdateSvc, logsSvc, state, cfg, logger)
	settingsH.SetOnAgentsImported(wsAgentH.ResetRateLimiter)

	authH := handler.NewAuthHandler(authSvc, cfg, version)
	authH.SetOIDC(oidcSvc)

	router := handler.NewRouter(handler.RouterDeps{
		Cfg:          cfg,
		AuthSvc:      authSvc,
		APITokenRepo: apiTokenRepo,
		AuthH:        authH,
		OIDCH:        handler.NewOIDCHandler(oidcSvc, authSvc, cfg),
		AgentH:       handler.NewAgentHandler(agentSvc, cfg, version),
		AlertH:       handler.NewAlertHandler(alertSvc),
		OSUpdateH:    handler.NewOSUpdateHandler(osUpdateSvc),
		LogsH:        handler.NewLogsHandler(logsSvc),
		ProbeH:       handler.NewProbeHandler(probeSvc),
		MaintH:       handler.NewMaintenanceHandler(maintSvc),
		IntegrationH: handler.NewIntegrationHandler(apiTokenRepo, agentSvc, probeSvc, alertSvc, settingsRepo),
		StatusPageH:  handler.NewStatusPageHandler(settingsRepo, agentSvc, probeSvc),
		SettingsH:    settingsH,
		WSAgentH:     wsAgentH,
		WebFS:        webFS,
	})

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	var bgWG sync.WaitGroup
	bgWG.Add(3)
	go func() {
		defer bgWG.Done()
		bus.Run(ctx)
	}()
	go func() {
		defer bgWG.Done()
		retentionSvc.Run(ctx)
	}()
	go func() {
		defer bgWG.Done()
		probeSvc.Run(ctx)
	}()

	addr := fmt.Sprintf("%s:%d", cfg.Bind, cfg.Port)
	srv := &http.Server{
		Addr:              addr,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		logger.Info("starting moenito-hub", "version", version, "addr", addr, "db", cfg.DBPath)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("http server error", "error", err)
			stop()
		}
	}()

	<-ctx.Done()
	logger.Info("shutting down moenito-hub")
	ingestSvc.Close()
	state.Close()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Warn("http server shutdown incomplete", "error", err)
	}
	bgWG.Wait()
}

func runHealthcheck(cfg *config.Config) int {
	host := cfg.Bind
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	u := fmt.Sprintf("http://%s/healthz", net.JoinHostPort(host, strconv.Itoa(cfg.Port)))
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(u)
	if err != nil {
		return 1
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}
