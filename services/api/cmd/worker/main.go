package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/salanium/syntropy/services/api/internal/outbox"
	"github.com/salanium/syntropy/services/api/internal/platform/config"
	"github.com/salanium/syntropy/services/api/internal/platform/db"
	"github.com/salanium/syntropy/services/api/internal/radiuswriter"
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

	prov := radiuswriter.NewProvisioner(pool)
	runner := outbox.NewRunner(pool, prov)
	slog.Info("syntropy worker started", "component", "worker")
	runner.Run(ctx)
	slog.Info("worker stopped")
}
