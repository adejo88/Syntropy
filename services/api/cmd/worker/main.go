package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/salanium/syntropy/services/api/internal/comms"
	"github.com/salanium/syntropy/services/api/internal/compensation"
	"github.com/salanium/syntropy/services/api/internal/credentials"
	"github.com/salanium/syntropy/services/api/internal/fleet"
	"github.com/salanium/syntropy/services/api/internal/gateway"
	"github.com/salanium/syntropy/services/api/internal/grace"
	"github.com/salanium/syntropy/services/api/internal/kms"
	"github.com/salanium/syntropy/services/api/internal/monnify"
	"github.com/salanium/syntropy/services/api/internal/opay"
	"github.com/salanium/syntropy/services/api/internal/outbox"
	"github.com/salanium/syntropy/services/api/internal/packages"
	"github.com/salanium/syntropy/services/api/internal/payments"
	"github.com/salanium/syntropy/services/api/internal/paystack"
	"github.com/salanium/syntropy/services/api/internal/platform/config"
	"github.com/salanium/syntropy/services/api/internal/platform/db"
	"github.com/salanium/syntropy/services/api/internal/radiuswriter"
	"github.com/salanium/syntropy/services/api/internal/retention"
	"github.com/salanium/syntropy/services/api/internal/socket"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("config", "error", err)
		os.Exit(1)
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: config.ParseLogLevel(cfg.LogLevel)}))
	slog.SetDefault(logger)

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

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
		WithWGSubnet(cfg.WGSubnet).
		WithRadiusSecret(cfg.RadiusSecret)
	cm := comms.NewService(pool, kmsProvider, cfg.CommsMock)
	gr := grace.NewService(pool)
	credSvc := credentials.NewService(pool, kmsProvider, cfg.PublicAPIBase)
	pkgSvc := packages.NewService(pool)
	psClient := paystack.NewClient(cfg.PaystackMock)
	gwReg := gateway.Registry{
		gateway.Paystack: paystack.NewAdapter(psClient),
		gateway.Monnify:  monnify.NewClient(cfg.PaystackMock),
		gateway.Opay:     opay.NewClient(cfg.PaystackMock),
	}
	paySvc := payments.NewService(pool, fleetSvc, pkgSvc, credSvc, psClient, cfg.PublicPortalBase).WithGateways(gwReg)
	runner := outbox.NewRunner(pool, prov, hub, cm, gr).WithFleet(fleetSvc).WithPayments(paySvc).WithRadiusSecret(cfg.RadiusSecret).
		WithCompensation(compensation.NewService(pool)).
		WithRetention(retention.NewService(pool, cm))
	go serveWorkerHealth(cfg.WorkerHealthAddr)
	slog.Info("syntropy worker started", "component", "worker", "hub", cfg.HubAgentBaseURL != "", "comms_mock", cfg.CommsMock)
	runner.Run(ctx)
	slog.Info("worker stopped")
}

func serveWorkerHealth(addr string) {
	if addr == "" {
		return
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok","component":"worker"}`))
	})
	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 3 * time.Second}
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		slog.Error("worker health", "error", err)
	}
}
