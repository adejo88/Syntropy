package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/agents"
	"github.com/salanium/syntropy/services/api/internal/audit"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/credentials"
	"github.com/salanium/syntropy/services/api/internal/docsapi"
	"github.com/salanium/syntropy/services/api/internal/fleet"
	"github.com/salanium/syntropy/services/api/internal/grace"
	"github.com/salanium/syntropy/services/api/internal/health"
	"github.com/salanium/syntropy/services/api/internal/kms"
	"github.com/salanium/syntropy/services/api/internal/orgs"
	"github.com/salanium/syntropy/services/api/internal/packages"
	"github.com/salanium/syntropy/services/api/internal/payments"
	"github.com/salanium/syntropy/services/api/internal/paystack"
	"github.com/salanium/syntropy/services/api/internal/platform/config"
	"github.com/salanium/syntropy/services/api/internal/platform/db"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
	"github.com/salanium/syntropy/services/api/internal/platform/middleware"
	"github.com/salanium/syntropy/services/api/internal/portal"
	"github.com/salanium/syntropy/services/api/internal/radiuswriter"
	"github.com/salanium/syntropy/services/api/internal/reports"
	"github.com/salanium/syntropy/services/api/internal/restore"
	"github.com/salanium/syntropy/services/api/internal/seed"
	"github.com/salanium/syntropy/services/api/internal/socket"
	"github.com/salanium/syntropy/services/api/internal/webhooks"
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

	ctx := context.Background()

	if err := db.RunMigrations(cfg.MigrateURL, migrations.FS, "."); err != nil {
		slog.Error("migrate", "error", err)
		os.Exit(1)
	}
	slog.Info("migrations applied")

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

	if err := seed.Admin(ctx, pool, kmsProvider, seed.AdminConfig{
		Email:       cfg.SeedAdminEmail,
		Password:    cfg.SeedAdminPassword,
		OrgName:     cfg.SeedAdminOrgName,
		DisplayName: cfg.SeedAdminDisplayName,
	}); err != nil {
		slog.Error("seed admin", "error", err)
		os.Exit(1)
	}

	tokenSvc := auth.NewTokenService(cfg.JWTAccessSecret, cfg.JWTRefreshSecret, cfg.JWTAccessTTL, cfg.JWTRefreshTTL)
	authSvc := auth.NewService(pool, tokenSvc)
	orgSvc := orgs.NewService(pool, kmsProvider)
	credSvc := credentials.NewService(pool, kmsProvider, cfg.PublicAPIBase)
	hubClient := fleet.NewHubClient(cfg.HubAgentBaseURL, cfg.HubAgentToken)
	fleetSvc := fleet.NewService(pool, kmsProvider, hubClient, cfg.RadiusHost, cfg.WGHubEndpoint, cfg.WGHubPublicKey, cfg.PublicPortalBase, cfg.PublicAPIBase)
	pkgSvc := packages.NewService(pool)
	psClient := paystack.NewClient(cfg.PaystackMock)
	paySvc := payments.NewService(pool, fleetSvc, pkgSvc, credSvc, psClient, cfg.PublicPortalBase)
	graceSvc := grace.NewService(pool)
	restoreSvc := restore.NewService(pool)
	prov := radiuswriter.NewProvisioner(pool).WithSocket(socket.NewAdapter())
	agentSvc := agents.NewService(pool, tokenSvc)
	reportSvc := reports.NewService(pool)

	authH := auth.NewHandler(authSvc)
	orgH := orgs.NewHandler(orgSvc)
	credH := credentials.NewHandler(credSvc)
	fleetH := fleet.NewHandler(fleetSvc)
	pkgH := packages.NewHandler(pkgSvc)
	portalH := portal.NewHandler(fleetSvc, pkgSvc, paySvc, graceSvc, restoreSvc)
	whH := webhooks.NewHandler(pool, paySvc, credSvc)
	payAdminH := payments.NewAdminHandler(paySvc)
	auditH := audit.NewHandler(pool)
	agentH := agents.NewHandler(agentSvc)
	reportH := reports.NewHandler(reportSvc)
	healthH := health.NewHandler(pool)
	docsH := docsapi.NewHandler()

	r := chi.NewRouter()
	r.Use(chimw.Recoverer)
	r.Use(chimw.RealIP)
	r.Use(middleware.RequestID)
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   cfg.CORSOrigins,
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "Idempotency-Key", "X-Request-Id"},
		ExposedHeaders:   []string{"X-Request-Id"},
		AllowCredentials: false,
		MaxAge:           300,
	}))

	r.Get("/healthz", healthH.Live)
	r.Get("/readyz", healthH.Ready)
	// OpenAPI + Scalar API Reference (PR-29 surface)
	r.Get("/openapi.yaml", docsH.OpenAPI)
	r.Get("/openapi.json", docsH.OpenAPI) // same YAML payload; clients may request either path
	r.Get("/docs", docsH.Scalar)
	r.Get("/docs/", docsH.Scalar)

	r.Route("/v1", func(r chi.Router) {
		r.Post("/auth/login", authH.Login)
		r.Post("/auth/agent/login", agentH.Login)
		r.Post("/auth/refresh", authH.Refresh)
		r.With(middleware.Authenticate(tokenSvc)).Post("/auth/logout", authH.Logout)

		r.Post("/orgs", orgH.Create)

		r.Get("/portal/{routerSlug}/packages", portalH.ListPackages)
		r.Post("/portal/intents", portalH.CreateIntent)
		r.Get("/portal/intents/{intentId}", portalH.GetIntent)
		r.Post("/portal/intents/{intentId}/grace", portalH.StartGrace)
		r.Post("/portal/restore", portalH.Restore)
		r.Post("/portal/redeem", agentH.Redeem)
		r.Get("/portal/entitlements/{entitlementId}/hotspot_login", func(w http.ResponseWriter, req *http.Request) {
			id, err := uuid.Parse(chi.URLParam(req, "entitlementId"))
			if err != nil {
				httpx.WriteError(w, http.StatusBadRequest, "PORTAL_INVALID_REQUEST", "invalid id")
				return
			}
			res, err := prov.RevealCredentials(req.Context(), id)
			if err != nil {
				httpx.WriteError(w, http.StatusNotFound, "ENT_NOT_FOUND", "entitlement or credentials not ready")
				return
			}
			if res.ServiceType == "pppoe" {
				httpx.WriteError(w, http.StatusConflict, "ENT_SERVICE_TYPE", "use /v1/portal/pppoe/credentials/{id} for PPPoE")
				return
			}
			out := map[string]any{
				"entitlement_id":         id,
				"hotspot_login_revealed": res.Already || res.Password == "",
			}
			if !res.Already && res.Password != "" {
				out["hotspot_login"] = map[string]string{"username": res.Username, "password": res.Password}
				out["hotspot_login_revealed"] = false
				if tok, err := restoreSvc.IssueToken(req.Context(), id); err == nil {
					out["restore_token"] = tok
				}
			} else {
				out["hotspot_login"] = map[string]string{"username": res.Username, "password": ""}
			}
			httpx.WriteJSON(w, http.StatusOK, out)
		})
		// Phase 4 — once-only PPPoE credentials
		r.Get("/portal/pppoe/credentials/{entitlementId}", func(w http.ResponseWriter, req *http.Request) {
			id, err := uuid.Parse(chi.URLParam(req, "entitlementId"))
			if err != nil {
				httpx.WriteError(w, http.StatusBadRequest, "PORTAL_INVALID_REQUEST", "invalid id")
				return
			}
			res, err := prov.RevealCredentials(req.Context(), id)
			if err != nil {
				httpx.WriteError(w, http.StatusNotFound, "ENT_NOT_FOUND", "entitlement or credentials not ready")
				return
			}
			if res.ServiceType != "pppoe" {
				httpx.WriteError(w, http.StatusConflict, "ENT_SERVICE_TYPE", "entitlement is not PPPoE")
				return
			}
			user := res.Username
			if res.PPPoEUser != nil && *res.PPPoEUser != "" {
				user = *res.PPPoEUser
			}
			out := map[string]any{
				"entitlement_id":       id,
				"username":             user,
				"credentials_revealed": res.Already || res.Password == "",
				"framed_pool":          res.FramedPool,
			}
			if !res.Already && res.Password != "" {
				out["password"] = res.Password
				out["credentials_revealed"] = false
			}
			httpx.WriteJSON(w, http.StatusOK, out)
		})
		r.Post("/webhooks/paystack/{pathToken}", whH.Paystack)
		r.Post("/webhooks/telegram/{pathToken}", whH.Telegram)

		r.Group(func(r chi.Router) {
			r.Use(middleware.Authenticate(tokenSvc))

			r.Get("/orgs/me", orgH.GetMe)
			r.Patch("/orgs/me", orgH.PatchMe)
			r.Get("/orgs/me/members", orgH.ListMembers)
			r.Post("/orgs/me/members", orgH.InviteMember)
			r.Get("/orgs/me/audit-logs", auditH.List)

			r.Put("/orgs/me/paystack", credH.PutPaystack)
			r.Get("/orgs/me/paystack", credH.GetPaystack)
			r.Put("/orgs/me/comms", credH.PutComms)
			r.Get("/orgs/me/comms", credH.GetComms)

			r.Get("/sites", fleetH.ListSites)
			r.Post("/sites", fleetH.CreateSite)
			r.Get("/routers", fleetH.ListRouters)
			r.Post("/routers", fleetH.CreateRouter)
			r.Get("/routers/{routerId}", fleetH.GetRouter)
			r.Post("/routers/{routerId}/bootstrap", fleetH.Bootstrap)

			r.Get("/packages", pkgH.List)
			r.Post("/packages", pkgH.Create)
			r.Get("/packages/{packageId}", pkgH.Get)
			r.Delete("/packages/{packageId}", pkgH.Delete)

			r.Post("/payments/verify", payAdminH.VerifyPaystack)

			r.Get("/agents", agentH.List)
			r.Post("/agents", agentH.Create)
			r.Post("/agents/{agentId}/wallet/topup", agentH.TopUp)
			r.Post("/agents/{agentId}/vouchers/batches", agentH.IssueVouchers)
			r.Get("/voucher-batches/{batchId}/print", agentH.PrintBatch)

			r.Get("/expenses", reportH.ListExpenses)
			r.Post("/expenses", reportH.CreateExpense)
			r.Delete("/expenses/{expenseId}", reportH.VoidExpense)
			r.Get("/reports/pnl", reportH.PnL)
			r.Get("/reports/revenue", reportH.Revenue)
		})
	})

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		slog.Info("syntropy core listening",
			"addr", cfg.HTTPAddr,
			"paystack_mock", cfg.PaystackMock,
			"component", "api",
		)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("server", "error", err)
			os.Exit(1)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
	slog.Info("shutdown complete")
}
