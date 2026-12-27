package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"moenito/agent/internal/collector"
	"moenito/agent/internal/config"
	"moenito/agent/internal/transport"
)

var version = "dev"

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	cfg, err := config.Load()
	if err != nil {
		logger.Error("configuration error", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	sysCol := collector.NewSystemCollector()
	var dockerCol *collector.DockerCollector
	if !cfg.DisableDocker {
		dockerCol = collector.NewDockerCollector(cfg.DockerHost)
	}
	updater := collector.NewUpdaterClient(cfg.UpdaterSock)
	osUpdates := collector.NewOSUpdatesCollector(updater)
	secCol := collector.NewSecurityCollector()
	logsCol := collector.NewLogsCollector(updater)
	extReg := collector.NewRegistry()
	extReg.Register(osUpdates)
	extReg.Register(secCol)
	extReg.Register(collector.NewInsightsCollector(updater))

	logger.Info("starting moenito-agent", "version", version, "hub", cfg.HubURL, "hostname", cfg.Hostname)
	client := transport.NewClient(cfg, version, sysCol, dockerCol, extReg, osUpdates, secCol, updater, logsCol, logger)
	client.Run(ctx)
	logger.Info("moenito-agent stopped")
}
