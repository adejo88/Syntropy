package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/salanium/syntropy/services/api/internal/comms"
	"github.com/salanium/syntropy/services/api/internal/fleet"
	"github.com/salanium/syntropy/services/api/internal/grace"
	"github.com/salanium/syntropy/services/api/internal/kms"
	"github.com/salanium/syntropy/services/api/internal/outbox"
	"github.com/salanium/syntropy/services/api/internal/platform/config"
	"github.com/salanium/syntropy/services/api/internal/platform/db"
	"github.com/salanium/syntropy/services/api/internal/radiuswriter"
	"github.com/salanium/syntropy/services/api/internal/socket"
	"github.com/salanium/syntropy/services/api/migrations"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	cfg, err := config.Load()
	if err != nil {
		slog.Error("config", "error", err)
		os.Exit(1)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	if err := db.RunMigrations(cfg.MigrateURL, migrations.FS, "."); err != nil {
		slog.Error("migrate", "error", err)
		os.Exit(1)
	}

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("database", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	kmsProvider, err := kms.NewLocalProvider(cfg.KMSMasterKey, cfg.KMSKeyID, cfg.KMSKeyVersion)
	if err != nil {
		slog.Error("kms", "error", err)
		os.Exit(1)
	}

	prov := radiuswriter.NewProvisioner(pool).WithSocket(socket.NewAdapter())
	hub := fleet.NewHubClient(cfg.HubAgentBaseURL, cfg.HubAgentToken)
	fleetSvc := fleet.NewService(pool, kmsProvider, hub, cfg.RadiusHost, cfg.WGHubEndpoint, cfg.WGHubPublicKey, cfg.PublicPortalBase, cfg.PublicAPIBase).
		WithWGSubnet(cfg.WGSubnet)
	cm := comms.NewService(pool, kmsProvider, true) // mock SMS/WA/TG by default in lab
	gr := grace.NewService(pool)
	runner := outbox.NewRunner(pool, prov, hub, cm, gr).WithFleet(fleetSvc)
	slog.Info("syntropy worker started", "component", "worker", "hub", cfg.HubAgentBaseURL != "")
	runner.Run(ctx)
	slog.Info("worker stopped")
}
