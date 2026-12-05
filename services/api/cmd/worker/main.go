package main

import (
	"context"
	"fmt"
	"github.com/salanium/syntropy/services/api/internal/orgpurge"
	"github.com/salanium/syntropy/services/api/internal/platformhealth"
	"github.com/salanium/syntropy/services/api/internal/platformmail"
	"github.com/salanium/syntropy/services/api/internal/registration"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/salanium/syntropy/services/api/internal/agents"
	"github.com/salanium/syntropy/services/api/internal/comms"
	"github.com/salanium/syntropy/services/api/internal/compensation"
	"github.com/salanium/syntropy/services/api/internal/credentials"
	"github.com/salanium/syntropy/services/api/internal/fleet"
	"github.com/salanium/syntropy/services/api/internal/gateway"
	"github.com/salanium/syntropy/services/api/internal/grace"
	"github.com/salanium/syntropy/services/api/internal/kms"
	"github.com/salanium/syntropy/services/api/internal/metrics"
	"github.com/salanium/syntropy/services/api/internal/monnify"
	"github.com/salanium/syntropy/services/api/internal/nomba"
	"github.com/salanium/syntropy/services/api/internal/opay"
	"github.com/salanium/syntropy/services/api/internal/outbox"
	"github.com/salanium/syntropy/services/api/internal/packages"
	"github.com/salanium/syntropy/services/api/internal/payments"
	"github.com/salanium/syntropy/services/api/internal/paystack"
	"github.com/salanium/syntropy/services/api/internal/platform/config"
	"github.com/salanium/syntropy/services/api/internal/platform/db"
	"github.com/salanium/syntropy/services/api/internal/platformbilling"
	"github.com/salanium/syntropy/services/api/internal/push"
	"github.com/salanium/syntropy/services/api/internal/radiuswriter"
	"github.com/salanium/syntropy/services/api/internal/retention"
	"github.com/salanium/syntropy/services/api/internal/socket"
	"github.com/salanium/syntropy/services/api/internal/voucherhash"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("config", "error", err)
		os.Exit(1)
	}
	cfg = config.ApplyWorkerDatabaseURL(cfg, os.Getenv("SYNTROPY_WORKER_DATABASE_URL"))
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

	if n, err := platformbilling.Backfill(ctx, pool); err != nil {
		slog.Error("platform subscription backfill", "error", err)
		os.Exit(1)
	} else if n > 0 {
		slog.Info("platform subscription backfill", "inserted", n)
	}

	kmsProvider, err := kms.NewLocalProvider(cfg.KMSMasterKey, cfg.KMSKeyID, cfg.KMSKeyVersion)
	if err != nil {
		slog.Error("kms", "error", err)
		os.Exit(1)
	}

	// AAA-04 (D4): same per-org pepper derivation the API uses, so both processes
	// hash a code to the same digest.
	codeHasher, err := voucherhash.New(cfg.KMSMasterKey)
	if err != nil {
		slog.Error("voucher code hasher", "error", err)
		os.Exit(1)
	}

	prov := radiuswriter.NewProvisioner(pool).WithSocket(socket.NewAdapter())
	hub := fleet.NewHubClient(cfg.HubAgentBaseURL, cfg.HubAgentToken)
	comp := compensation.NewService(pool)
	fleetSvc := fleet.NewService(pool, kmsProvider, hub, cfg.RadiusHost, cfg.WGHubEndpoint, cfg.WGHubPublicKey, cfg.PublicPortalBase, cfg.PublicAPIBase).
		WithWGSubnet(cfg.WGSubnet).
		WithRadiusSecret(cfg.RadiusSecret).
		WithOutageGaps(comp)
	cm := comms.NewService(pool, kmsProvider, cfg.CommsMock)
	gr := grace.NewService(pool)
	credSvc := credentials.NewService(pool, kmsProvider, cfg.PublicAPIBase)
	pkgSvc := packages.NewService(pool)
	psClient := paystack.NewClient(cfg.PaystackMock)
	gwReg := gateway.Registry{
		gateway.Paystack: paystack.NewAdapter(psClient),
		gateway.Monnify:  monnify.NewClient(cfg.PaystackMock),
		gateway.Opay:     opay.NewClient(cfg.PaystackMock),
		gateway.Nomba:    nomba.NewClient(cfg.PaystackMock),
	}
	paySvc := payments.NewService(pool, fleetSvc, pkgSvc, credSvc, psClient, cfg.PublicPortalBase).WithGateways(gwReg)
	runner := outbox.NewRunner(pool, prov, hub, cm, gr).WithFleet(fleetSvc).WithPayments(paySvc).WithRadiusSecret(cfg.RadiusSecret).
		WithCompensation(comp).
		WithRetention(retention.NewService(pool, cm)).
		WithAccountingWindows(cfg.AccountingFreshAfter, cfg.AccountingStaleAfter)
	if cfg.PlatformBilling {
		runner = runner.WithPlatformSweep(cfg.PlatformPastDueDays)
	}
	if path := os.Getenv("SYNTROPY_FCM_CREDENTIALS_FILE"); path != "" {
		fcm, err := push.NewFCM(ctx, path)
		if err != nil {
			slog.Error("fcm", "error", err)
			os.Exit(1)
		}
		runner = runner.WithPush(push.NewService(pool), fcm)
	}
	go serveWorkerHealth(cfg.WorkerHealthAddr)

	// FR-52: worker, outbox, radius and wireguard heartbeats from DB data only.
	go platformhealth.Loop(ctx, "worker", func(c context.Context) error {
		return platformhealth.ReportWorkerAccounting(c, pool, cfg.AccountingFreshAfter)
	})

	// FR-66: platform email (owner invites, reset links) through Resend.
	// FR-76: purge orgs deleted more than 30 days ago (hourly).
	go orgpurge.Loop(ctx, pool, time.Hour)
	// Company registration retention (000082): unverified 30 d, rejected 90 d,
	// approved PII scrubbed after 180 d. Runs even with registration closed.
	go registration.PurgeLoop(ctx, registration.NewService(pool, "", false).Purge, 6*time.Hour)
	if sender, why := platformmail.FromEnv(os.Getenv); sender != nil {
		go platformmail.NewRunner(pool, sender).Run(ctx)
		slog.Info("platform email enabled", "provider", "resend")
	} else {
		slog.Info("platform email disabled", "reason", why)
	}

	// AAA-04 (D4): rewrite pre-keyed voucher digests in the background, so a
	// backlog never delays the outbox runner. Idempotent, and rows it cannot open
	// are left for the redeem path rather than retried forever.
	go func() {
		agentSvc := agents.NewService(pool, nil).WithKMS(kmsProvider).WithCodeHasher(codeHasher)
		n, err := agentSvc.BackfillKeyedHashes(ctx)
		if n > 0 {
			slog.Info("voucher code backfill", "converted", n)
		}
		if err != nil {
			slog.Warn("voucher code backfill", "error", err, "converted", n)
		}
	}()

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
	mux.HandleFunc("/metrics", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		fmt.Fprintf(w, "syntropy_accounting_sync_success_timestamp_seconds %d\n", metrics.AccountingSyncSuccessNanos.Load()/int64(time.Second))
		fmt.Fprintf(w, "syntropy_accounting_sync_duration_seconds %g\n", float64(metrics.AccountingSyncDurationNanos.Load())/float64(time.Second))
		fmt.Fprintf(w, "syntropy_accounting_sync_failures_total %d\n", metrics.AccountingSyncFailures.Load())
		fmt.Fprintf(w, "syntropy_accounting_missing_starts %d\n", metrics.AccountingMissingStarts.Load())
		fmt.Fprintf(w, "syntropy_accounting_stale_open %d\n", metrics.AccountingStaleOpen.Load())
		fmt.Fprintf(w, "syntropy_accounting_usage_mismatches %d\n", metrics.AccountingUsageMismatches.Load())
		fmt.Fprintf(w, "syntropy_accounting_counter_regressions %d\n", metrics.AccountingCounterRegressions.Load())
		fmt.Fprintf(w, "syntropy_accounting_fresh_closed_sessions %d\n", metrics.AccountingFreshClosedSessions.Load())
		fmt.Fprintf(w, "syntropy_accounting_stale_closed_total %d\n", metrics.AccountingStaleClosed.Load())
		fmt.Fprintf(w, "syntropy_accounting_coa_acks_total %d\n", metrics.AccountingCoAACKs.Load())
		fmt.Fprintf(w, "syntropy_accounting_coa_naks_total %d\n", metrics.AccountingCoANAKs.Load())
		fmt.Fprintf(w, "syntropy_accounting_coa_failures_total %d\n", metrics.AccountingCoAFailures.Load())
		fmt.Fprintf(w, "syntropy_accounting_coa_router_fallbacks_total %d\n", metrics.AccountingCoARouterFallbacks.Load())
		fmt.Fprintf(w, "syntropy_accounting_mismatch_streak %d\n", metrics.AccountingMismatchStreak.Load())
	})
	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 3 * time.Second}
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		slog.Error("worker health", "error", err)
	}
}
