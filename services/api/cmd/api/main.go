package main

import (
	"context"
	"errors"
	"github.com/salanium/syntropy/services/api/internal/platformhealth"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/accounting"
	"github.com/salanium/syntropy/services/api/internal/activation"
	"github.com/salanium/syntropy/services/api/internal/agents"
	"github.com/salanium/syntropy/services/api/internal/audit"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/compensation"
	"github.com/salanium/syntropy/services/api/internal/credentials"
	"github.com/salanium/syntropy/services/api/internal/customeraccess"
	"github.com/salanium/syntropy/services/api/internal/customeraccounts"
	"github.com/salanium/syntropy/services/api/internal/customers"
	"github.com/salanium/syntropy/services/api/internal/docsapi"
	"github.com/salanium/syntropy/services/api/internal/entitlements"
	"github.com/salanium/syntropy/services/api/internal/fleet"
	"github.com/salanium/syntropy/services/api/internal/gateway"
	"github.com/salanium/syntropy/services/api/internal/grace"
	"github.com/salanium/syntropy/services/api/internal/health"
	"github.com/salanium/syntropy/services/api/internal/kms"
	"github.com/salanium/syntropy/services/api/internal/metrics"
	"github.com/salanium/syntropy/services/api/internal/monnify"
	"github.com/salanium/syntropy/services/api/internal/nomba"
	"github.com/salanium/syntropy/services/api/internal/onboard"
	"github.com/salanium/syntropy/services/api/internal/opay"
	"github.com/salanium/syntropy/services/api/internal/orgs"
	"github.com/salanium/syntropy/services/api/internal/outbox"
	"github.com/salanium/syntropy/services/api/internal/packages"
	"github.com/salanium/syntropy/services/api/internal/payments"
	"github.com/salanium/syntropy/services/api/internal/paystack"
	"github.com/salanium/syntropy/services/api/internal/platform/config"
	"github.com/salanium/syntropy/services/api/internal/platform/db"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
	"github.com/salanium/syntropy/services/api/internal/platform/middleware"
	"github.com/salanium/syntropy/services/api/internal/platformadmin"
	"github.com/salanium/syntropy/services/api/internal/platformbilling"
	"github.com/salanium/syntropy/services/api/internal/platformmail"
	"github.com/salanium/syntropy/services/api/internal/portal"
	"github.com/salanium/syntropy/services/api/internal/push"
	"github.com/salanium/syntropy/services/api/internal/radiusops"
	"github.com/salanium/syntropy/services/api/internal/radiuswriter"
	"github.com/salanium/syntropy/services/api/internal/ratelimit"
	"github.com/salanium/syntropy/services/api/internal/registration"
	"github.com/salanium/syntropy/services/api/internal/reports"
	"github.com/salanium/syntropy/services/api/internal/restore"
	"github.com/salanium/syntropy/services/api/internal/seed"
	"github.com/salanium/syntropy/services/api/internal/sessions"
	"github.com/salanium/syntropy/services/api/internal/socket"
	"github.com/salanium/syntropy/services/api/internal/support"
	"github.com/salanium/syntropy/services/api/internal/voucherhash"
	"github.com/salanium/syntropy/services/api/internal/webhooks"
	"github.com/salanium/syntropy/services/api/migrations"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("config", "error", err)
		os.Exit(1)
	}
	if err := config.RejectWorkerDatabaseURL(cfg.DatabaseURL); err != nil {
		slog.Error("config", "error", err)
		os.Exit(1)
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: config.ParseLogLevel(cfg.LogLevel)}))
	slog.SetDefault(logger)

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

	// AAA-04 (D4): voucher codes are hashed under a per-org pepper derived from the
	// same master key, so a table dump is no longer an offline guessing contest.
	codeHasher, err := voucherhash.New(cfg.KMSMasterKey)
	if err != nil {
		slog.Error("voucher code hasher", "error", err)
		os.Exit(1)
	}

	// Activation codes use the same keyed-digest posture, platform-scoped.
	actHasher, err := activation.New(cfg.KMSMasterKey)
	if err != nil {
		slog.Error("activation code hasher", "error", err)
		os.Exit(1)
	}

	// Lab-only seed: skipped when email/password empty (production VPS: no seed org).
	if cfg.SeedAdminEmail != "" && cfg.SeedAdminPassword != "" {
		if err := seed.Admin(ctx, pool, kmsProvider, seed.AdminConfig{
			Email:       cfg.SeedAdminEmail,
			Password:    cfg.SeedAdminPassword,
			OrgName:     cfg.SeedAdminOrgName,
			DisplayName: cfg.SeedAdminDisplayName,
		}); err != nil {
			slog.Error("seed admin", "error", err)
			os.Exit(1)
		}
	} else {
		slog.Info("seed admin skipped (no SYNTROPY_SEED_ADMIN_EMAIL/PASSWORD)")
	}

	// Platform host origins: plat and the refresh cookie are issued only here.
	auth.SetAdminOrigins(cfg.AdminOrigins)
	trustedProxies, err := middleware.ParseTrustedProxies(cfg.TrustedProxyCIDRs)
	if err != nil {
		slog.Error("SYNTROPY_TRUSTED_PROXY_CIDRS", "error", err)
		os.Exit(1)
	}

	tokenSvc := auth.NewTokenService(cfg.JWTAccessSecret, cfg.JWTRefreshSecret, cfg.JWTAccessTTL, cfg.JWTRefreshTTL).
		WithIssuerAudience(cfg.JWTIssuer, cfg.JWTAudience)
	authSvc := auth.NewService(pool, tokenSvc).WithMFA(kmsProvider)
	orgSvc := orgs.NewService(pool, kmsProvider).WithInvites(orgs.InviteConfig{
		AppBase:      cfg.PublicAppBase,
		EmailEnabled: platformmail.Enabled(os.Getenv),
	})

	onboardSvc := onboard.NewService(pool, kmsProvider, orgSvc, authSvc, onboard.EdgeConfig{
		PublicHost:      cfg.PublicHost,
		WGEndpoint:      cfg.WGHubEndpoint,
		WGHubPublicKey:  cfg.WGHubPublicKey,
		WGSubnet:        cfg.WGSubnet,
		RadiusHost:      cfg.RadiusHost,
		RadiusAuthPort:  cfg.RadiusAuthPort,
		RadiusAcctPort:  cfg.RadiusAcctPort,
		HubAgentURL:     firstNonEmpty(cfg.HubAgentBaseURL, "http://127.0.0.1:8090"),
		HubAgentToken:   cfg.HubAgentToken,
		RequireComplete: cfg.ProvisionStrict, // only fail signup if platform edge env incomplete
	})
	onboardH := onboard.NewHandler(onboardSvc, cfg.AllowSignup).WithRegistration(cfg.AllowRegistration)

	// Platform admin seed (SYNTROPY_PLATFORM_ADMIN_EMAIL), FR-58: promotes an
	// existing account and logs a one-time /platform/setup?t= link on the admin host. It never
	// creates an org or user; an unknown email is logged as an error and the
	// api keeps serving (no crash loop on a fresh deploy).
	if _, err := platformadmin.Seed(ctx, pool, platformadmin.SeedConfig{Email: cfg.PlatformAdminEmail}); err != nil {
		if errors.Is(err, platformadmin.ErrSeedUnknownEmail) {
			slog.Error("platform admin seed refused", "error", err)
		} else {
			slog.Error("platform admin seed", "error", err)
			os.Exit(1)
		}
	}
	activationSvc := activation.NewService(pool, actHasher, onboardSvc)
	activationH := activation.NewHandler(activationSvc)
	// Console org creation goes through the same onboarding pipeline as
	// self-serve, without an activation code. Mail is sent by the worker; the
	// api only needs to know whether mail is configured (never the key value).
	// FR-52: the api reports its own heartbeat; the console reads rows only.
	go platformhealth.Loop(ctx, "api", func(c context.Context) error { return platformhealth.ReportAPI(c, pool) })
	platformAdminH := platformadmin.NewHandler(pool, tokenSvc).WithKMS(kmsProvider).WithLifecycle(platformadmin.Lifecycle{
		Provisioner:  onboardSvc,
		AppBase:      cfg.PublicAppBase,
		EmailEnabled: platformmail.Enabled(os.Getenv),
	})
	credSvc := credentials.NewService(pool, kmsProvider, cfg.PublicAPIBase)
	hubClient := fleet.NewHubClient(cfg.HubAgentBaseURL, cfg.HubAgentToken)
	fleetSvc := fleet.NewService(pool, kmsProvider, hubClient, cfg.RadiusHost, cfg.WGHubEndpoint, cfg.WGHubPublicKey, cfg.PublicPortalBase, cfg.PublicAPIBase).
		WithRadiusPorts(cfg.RadiusAuthPort, cfg.RadiusAcctPort).
		WithBootstrapEnvFallback(cfg.BootstrapAllowEnvFallback).
		WithWGSubnet(cfg.WGSubnet).
		WithWGHubAddress(cfg.WGHubAddress).
		WithSyslogEnabled(cfg.SyslogEnable).
		WithRadiusSecret(cfg.RadiusSecret).
		WithOutageGaps(compensation.NewService(pool))
	if cfg.PlatformBilling {
		fleetSvc = fleetSvc.WithPlatformBilling(true)
	}
	if err := fleetSvc.EnsurePlatformNAS(ctx); err != nil {
		slog.Error("seed platform NAS catch-all", "error", err)
		os.Exit(1)
	}
	pkgSvc := packages.NewService(pool)
	if cfg.PlatformBilling {
		pkgSvc = pkgSvc.WithPlatformBilling(true)
	}
	psClient := paystack.NewClient(cfg.PaystackMock)
	billingH := platformbilling.NewOwnerHandler(platformbilling.NewOwner(pool, psClient, platformbilling.OwnerConfig{
		Open:        cfg.PlatformBilling,
		Secret:      cfg.PlatformPaystackSecret,
		AppBase:     cfg.PublicAppBase,
		PastDueDays: cfg.PlatformPastDueDays,
	}))
	// Multi-gateway registry (BYOK Paystack / Monnify / OPay / Nomba)
	gwReg := gateway.Registry{
		gateway.Paystack: paystack.NewAdapter(psClient),
		gateway.Monnify:  monnify.NewClient(cfg.PaystackMock), // reuse mock flag for lab
		gateway.Opay:     opay.NewClient(cfg.PaystackMock),
		gateway.Nomba:    nomba.NewClient(cfg.PaystackMock),
	}
	paySvc := payments.NewService(pool, fleetSvc, pkgSvc, credSvc, psClient, cfg.PublicPortalBase).WithGateways(gwReg)
	if cfg.PlatformBilling {
		paySvc = paySvc.WithPlatformBilling(true)
	}
	graceSvc := grace.NewService(pool)
	restoreSvc := restore.NewService(pool)
	prov := radiuswriter.NewProvisioner(pool).WithSocket(socket.NewAdapter())
	agentSvc := agents.NewService(pool, tokenSvc).WithKMS(kmsProvider).WithCodeHasher(codeHasher).WithProvisioner(prov).WithRestore(restoreSvc)
	// Voucher takeover kicks the old phone through the worker's CoA path
	// (router-API fallback), synchronously with a short timeout.
	takeoverKicker := outbox.NewRunner(pool, nil, hubClient, nil, nil).WithFleet(fleetSvc).WithRadiusSecret(cfg.RadiusSecret).TakeoverKicker()
	agentSvc = agentSvc.WithTakeover(cfg.VoucherTakeover, takeoverKicker).WithFreshAfter(cfg.AccountingFreshAfter)
	if cfg.PlatformBilling {
		agentSvc = agentSvc.WithPlatformBilling(true)
	}
	paySvc = paySvc.WithVouchers(agentSvc)
	custSvc := customers.NewService(pool)
	paySvc = paySvc.WithCustomers(custSvc)
	reportSvc := reports.NewService(pool)
	entSvc := entitlements.NewService(pool)
	radiusOpsSvc := radiusops.NewService(pool)

	authH := auth.NewHandler(authSvc)
	orgH := orgs.NewHandler(orgSvc).WithAuth(authSvc)
	credH := credentials.NewHandler(credSvc)
	fleetH := fleet.NewHandler(fleetSvc)
	pkgH := packages.NewHandler(pkgSvc)
	portalH := portal.NewHandler(fleetSvc, pkgSvc, paySvc, graceSvc, restoreSvc).WithCredentials(credSvc).WithPool(pool).WithDeviceRestorer(agentSvc)
	captiveH := portal.NewCaptiveHandler(fleetSvc, pkgSvc, portal.NewPGSessions(pool, codeHasher).WithFreshAfter(cfg.AccountingFreshAfter), cfg.PublicPortalBase)
	whH := webhooks.NewHandler(pool, paySvc, credSvc).WithGateways(gwReg)
	payAdminH := payments.NewAdminHandler(paySvc)
	auditH := audit.NewHandler(pool)
	agentH := agents.NewHandler(agentSvc)
	reportH := reports.NewHandler(reportSvc)
	financeH := accounting.NewHandler(accounting.NewService(pool))
	sessionSvc := sessions.NewService(pool).WithFreshAfter(cfg.AccountingFreshAfter)
	sessionH := sessions.NewHandler(sessionSvc)
	supportH := support.NewHandler(support.NewService(pool).WithAccountingWindows(cfg.AccountingFreshAfter, cfg.AccountingStaleAfter).WithPortalBase(cfg.PublicPortalBase).WithVouchers(agentSvc))
	entH := entitlements.NewHandler(entSvc)
	custH := customers.NewHandler(custSvc)
	accountH, err := customeraccounts.NewHandler(customeraccounts.NewService(pool), cfg.PublicPortalBase).WithTrustedProxies(cfg.CustomerTrustedProxyCIDRs)
	if err != nil {
		slog.Error("customer proxy configuration", "error", err)
		os.Exit(1)
	}
	pushH := push.NewHandler(push.NewService(pool))
	radiusOpsH := radiusops.NewHandler(radiusOpsSvc)
	var platformBillH *platformbilling.Handler
	if cfg.PlatformBilling {
		platformBillH = platformbilling.NewHandler(platformbilling.New(pool, psClient, platformbilling.Config{
			Secret:      cfg.PlatformPaystackSecret,
			AmountKobo:  cfg.PlatformPlanAmountKobo,
			PastDueDays: cfg.PlatformPastDueDays,
			TrialDays:   cfg.PlatformTrialDays,
		}))
	}
	healthH := health.NewHandler(pool)
	docsH := docsapi.NewHandler()

	r := chi.NewRouter()
	r.Use(chimw.Recoverer)
	// Spoof-proof client address: X-Forwarded-For only from trusted proxies.
	r.Use(middleware.ClientIP(trustedProxies))
	r.Use(accountH.Optional)
	r.Use(middleware.RequestID)
	r.Use(middleware.Source)
	r.Use(middleware.AccessLog)
	r.Use(cors.Handler(apiCORS(cfg.CORSOrigins)))

	// Browser-friendly root for the dedicated API host: a bare chi 404 at /
	// read as "the API is down" when the host is opened in a browser.
	r.Get("/", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, map[string]string{
			"service": "syntropy-api",
			"status":  "ok",
			"health":  "/healthz",
			"docs":    "/openapi.yaml",
		})
	})
	r.Get("/healthz", healthH.Live)
	// Hotspot captive-portal templates the router fetches at bootstrap —
	// registered at the ROOT (no /v1) because the emitted fetch URL has no
	// prefix; device-verified gap 2026-10-04 (handler existed, never wired).
	r.Get("/hotspot/*", fleet.ServeHotspotFile(cfg.PublicPortalBase))
	r.Get("/readyz", healthH.Ready)
	r.Get("/metrics", healthH.Metrics)
	if cfg.DocsPublic || !config.ProductionLocked(cfg.Env, cfg.PublicAPIBase, cfg.PublicPortalBase) {
		r.Get("/openapi.yaml", docsH.OpenAPI)
		r.Get("/openapi.json", docsH.OpenAPI)
		r.Get("/docs", docsH.Scalar)
		r.Get("/docs/", docsH.Scalar)
	}

	r.Route("/v1", func(r chi.Router) {
		accountH.Routes(r)
		r.Post("/auth/login", authH.Login)
		r.Post("/auth/agent/login", agentH.Login)
		r.Post("/auth/refresh", authH.Refresh)
		// Logout clears the platform refresh cookie without a Bearer token.
		r.Post("/auth/logout", authH.Logout)

		r.Get("/public/sites/{siteId}/media/{kind}", fleetH.GetPublicSiteMedia)
		r.Get("/captive/{routerSlug}", captiveH.State)
		r.Get("/captive/{routerSlug}/stats", captiveH.SessionStats)
		r.Get("/portal/{routerSlug}/session/stats", captiveH.SessionStats)
		r.Get("/portal/{routerSlug}/packages", portalH.ListPackages)
		r.Get("/portal/{routerSlug}/payment-methods", portalH.ListPaymentMethods)
		r.Post("/portal/intents", portalH.CreateIntent)
		r.Get("/portal/intents/{intentId}", portalH.GetIntent)
		r.Post("/portal/intents/{intentId}/confirm", portalH.ConfirmIntent)
		r.Post("/portal/intents/{intentId}/recover", portalH.RecoverIntent)
		r.Post("/portal/{routerSlug}/recover", portalH.RecoverRouter)
		r.Post("/portal/intents/{intentId}/grace", portalH.StartGrace)
		r.Post("/portal/restore", portalH.Restore)
		r.Post("/portal/restore/rotate", portalH.RestoreRotate)
		r.Post("/portal/redeem", agentH.Redeem)
		r.Post("/portal/voucher/redeem", agentH.Redeem)
		revealRL := ratelimit.New(20, time.Minute)
		r.Get("/portal/entitlements/{entitlementId}/hotspot_login", func(w http.ResponseWriter, req *http.Request) {
			if !revealRL.Allow("hs:" + req.RemoteAddr) {
				httpx.WriteError(w, http.StatusTooManyRequests, "RATE_LIMITED", "Too many requests")
				return
			}
			id, err := uuid.Parse(chi.URLParam(req, "entitlementId"))
			if err != nil {
				httpx.WriteError(w, http.StatusBadRequest, "PORTAL_INVALID_REQUEST", "invalid id")
				return
			}
			if err := customeraccess.Check(req.Context(), pool, "entitlement", id); err != nil {
				httpx.WriteError(w, 403, "CUSTOMER_AUTH_REQUIRED", "Sign in to the account that owns this plan")
				return
			}
			proof := strings.TrimSpace(req.Header.Get("X-Proof-Code"))
			if proof == "" {
				proof = strings.TrimSpace(req.URL.Query().Get("proof_code"))
			}
			if proof != "" {
				if !radiuswriter.VoucherProofOK(req.Context(), pool, codeHasher, id, proof) {
					httpx.WriteError(w, http.StatusUnauthorized, "PROOF_INVALID", "Could not restore that session.")
					return
				}
				sess, err := restoreSvc.LoadSession(req.Context(), id)
				if err != nil {
					if errors.Is(err, restore.ErrExpired) {
						httpx.WriteError(w, http.StatusGone, "SESSION_EXPIRED", "Your session ended. Buy a plan or redeem a new voucher.")
						return
					}
					httpx.WriteError(w, http.StatusNotFound, "ENT_NOT_FOUND", "entitlement or credentials not ready")
					return
				}
				httpx.WriteJSON(w, http.StatusOK, map[string]any{
					"entitlement_id":         id,
					"hotspot_login_revealed": false,
					"restored":               true,
					"hotspot_login":          map[string]string{"username": sess.Username, "password": sess.Password},
				})
				return
			}
			if err := customeraccess.Check(req.Context(), pool, "entitlement", id); err != nil {
				httpx.WriteError(w, 403, "CUSTOMER_AUTH_REQUIRED", "Sign in to the account that owns this plan")
				return
			}
			tok := req.Header.Get("X-Handoff-Token")
			if tok == "" {
				tok = req.URL.Query().Get("handoff")
			}
			if !paySvc.ValidHandoffForEntitlement(req.Context(), id, tok) {
				httpx.WriteError(w, http.StatusUnauthorized, "HANDOFF_REQUIRED", "reveal token required")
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
			if res.Password != "" {
				out["hotspot_login"] = map[string]string{"username": res.Username, "password": res.Password}
				out["hotspot_login_revealed"] = res.Already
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
			if !revealRL.Allow("pp:" + req.RemoteAddr) {
				httpx.WriteError(w, http.StatusTooManyRequests, "RATE_LIMITED", "Too many requests")
				return
			}
			id, err := uuid.Parse(chi.URLParam(req, "entitlementId"))
			if err != nil {
				httpx.WriteError(w, http.StatusBadRequest, "PORTAL_INVALID_REQUEST", "invalid id")
				return
			}
			if err := customeraccess.Check(req.Context(), pool, "entitlement", id); err != nil {
				httpx.WriteError(w, 403, "CUSTOMER_AUTH_REQUIRED", "Sign in to the account that owns this plan")
				return
			}
			tok := req.Header.Get("X-Handoff-Token")
			if tok == "" {
				tok = req.URL.Query().Get("handoff")
			}
			if !paySvc.ValidHandoffForEntitlement(req.Context(), id, tok) {
				httpx.WriteError(w, http.StatusUnauthorized, "HANDOFF_REQUIRED", "reveal token required")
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
			if res.Password != "" {
				out["password"] = res.Password
				out["credentials_revealed"] = res.Already
			}
			httpx.WriteJSON(w, http.StatusOK, out)
		})
		// Specific webhook paths before the generic {provider} matcher.
		// The owner checkout webhook stays unmounted unless SYNTROPY_PLATFORM_BILLING=1.
		if cfg.PlatformBilling {
			r.Post("/webhooks/platform/paystack", billingH.Webhook)
		}
		r.Post("/webhooks/paystack/{pathToken}", whH.Paystack)
		r.Post("/webhooks/telegram/{pathToken}", whH.Telegram)
		r.Post("/webhooks/{provider}/{pathToken}", whH.Provider)

		// Zero-touch bootstrap: router fetches .rsc by unguessable path token (no JWT)
		r.Get("/bootstrap/{token}/rsc", fleetH.FetchBootstrapRSC)
		// Stage-1 confirm-or-wait poll (flat text; HTTP 200 so /tool fetch keeps the body)
		r.Get("/bootstrap/{token}/confirm", fleetH.ConfirmStage1)
		// Router trust anchor for fetch validation (EN-01; TOFU on first import)
		r.Get("/pki/syntropy-root.crt", fleetH.EdgeCACert)
		// Phase-B network config script download (public path token)
		r.Get("/network-config/{token}/rsc", fleetH.FetchNetworkConfigRSC)
		// Router edge telemetry (path token; GET query from MikroTik /tool fetch)
		r.Get("/edge/telemetry/{token}", fleetH.EdgeTelemetry)
		r.Post("/edge/telemetry/{token}", fleetH.EdgeTelemetry)
		// Enrollment (EN-14): seed script exchanges a single-use token for its
		// per-router config. 30/minute per source IP here. 30/hour per org is
		// applied in EnrollEdge after the token resolves an organization.
		// Both limiters are process-local. A second API replica would need a
		// shared store; do not add one on this single-process VPS.
		enrollRL := ratelimit.New(30, time.Minute)
		r.Post("/edge/enroll", func(w http.ResponseWriter, req *http.Request) {
			if !enrollRL.Allow("enroll:" + req.RemoteAddr) {
				metrics.NoteRateLimitDenied("edge/enroll", "ip")
				httpx.WriteError(w, http.StatusTooManyRequests, "RATE_LIMITED", "Too many requests")
				return
			}
			fleetH.EdgeEnroll(w, req)
		})

		// One-time platform-admin password setup (token comes from the api
		// startup log; public but single-use and rate-limited).
		r.Post("/platform/admin/setup", platformAdminH.CompleteSetup)

		// Tenant activation codes: on a locked host this is THE onboarding
		// path, so validate/redeem mount regardless of SYNTROPY_ALLOW_SIGNUP.
		// Redeem consumes a single-use code before running CreateOrganization.
		r.Post("/activation/validate", activationH.Validate)
		r.Post("/activation/redeem", activationH.Redeem)

		// Public org onboarding (Get started → provision job). The create route
		// mounts only when SYNTROPY_ALLOW_SIGNUP allows it; closed means
		// unmounted, so a locked deployment answers 404 rather than advertising
		// a refusing endpoint.
		// Public "Register your company" applications. Unmounted (404) unless
		// SYNTROPY_ALLOW_REGISTRATION=1. An application never creates an org:
		// a platform superadmin approves it from the console.
		if cfg.AllowRegistration {
			regOpts := registration.Options{PrivacyURL: cfg.PrivacyURL, TermsURL: cfg.TermsURL}
			if cfg.TurnstileSecret != "" {
				hosts := cfg.TurnstileHostnames
				if len(hosts) == 0 {
					if u, err := url.Parse(cfg.PublicAppBase); err == nil && u.Hostname() != "" {
						hosts = []string{strings.ToLower(u.Hostname())}
					}
				}
				regOpts.TurnstileSiteKey = cfg.TurnstileSiteKey
				regOpts.Human = &registration.Turnstile{Secret: cfg.TurnstileSecret, Hostnames: hosts, Action: "register"}
			}
			emailOn := platformmail.Enabled(os.Getenv)
			regH := registration.NewHandler(registration.NewService(pool, cfg.PublicAppBase, emailOn), emailOn, cfg.JWTAccessSecret, regOpts)
			r.Get("/public/registrations/config", regH.Config)
			r.Post("/public/registrations", regH.Submit)
			r.Post("/public/registrations/verify", regH.Verify)
			slog.Info("company registration open", "email_verification", emailOn, "turnstile", regOpts.Human != nil)
		}
		r.Get("/onboarding/signup-state", onboardH.SignupState)
		r.Get("/onboarding/plans", onboardH.ListPlans)
		if onboardH.SignupEnabled() {
			r.Post("/onboarding/organizations", onboardH.CreateOrganization)
		}
		// Job poll/retry/complete are capability-token gated
		// (X-Onboarding-Token), so they are safe to expose whenever tenants are
		// created — including activation-code redemption on locked hosts.
		r.Get("/onboarding/jobs/{jobId}", onboardH.GetJob)
		r.Post("/onboarding/jobs/{jobId}/retry", onboardH.RetryJob)
		r.Post("/onboarding/jobs/{jobId}/complete", onboardH.Complete)

		r.Group(func(r chi.Router) {
			r.Use(middleware.Authenticate(tokenSvc))
			// Agent tokens have plat=false. A plat member token is rejected.
			r.Use(middleware.ForbidPlat())
			r.Post("/agents/{agentId}/vouchers/batches", agentH.IssueVouchers)
		})

		r.Group(func(r chi.Router) {
			r.Use(middleware.Authenticate(tokenSvc))
			r.Use(middleware.RequireTyp("member"))
			// Tenant routes reject plat. Platform routes are a separate group.
			r.Use(middleware.ForbidPlat())
			// FR-54: a locked user's access token stops working at once.
			r.Use(middleware.RequireActiveUser(middleware.DBActiveUserLookup(pool)))

			r.Get("/auth/memberships", orgH.ListMemberships)
			r.Post("/auth/switch-org", orgH.SwitchOrg)

			r.Get("/orgs/me", orgH.GetMe)
			r.Get("/orgs/me/billing", billingH.Get)
			r.Post("/orgs/me/billing/checkout", billingH.Checkout)
			r.Post("/orgs/me/billing/cancel", billingH.Cancel)
			r.Post("/me/devices", pushH.Register)
			r.Delete("/me/devices/{id}", pushH.Delete)
			r.Patch("/orgs/me", orgH.PatchMe)
			r.Post("/orgs/me/privacy/erase", orgH.EraseSubject)
			r.Get("/orgs/me/network-profile", onboardH.GetNetworkProfile)
			r.Get("/orgs/me/members", orgH.ListMembers)
			r.Post("/orgs/me/members", orgH.InviteMember)
			r.Patch("/orgs/me/members/{memberId}", orgH.UpdateMember)
			r.Delete("/orgs/me/members/{memberId}", orgH.RemoveMember)
			r.Post("/orgs/me/members/{memberId}/resend", orgH.ResendInvite)
			r.Post("/orgs/me/transfer-ownership", orgH.TransferOwnership)
			r.Get("/me", authH.GetMe)
			r.Patch("/me", authH.PatchMe)
			r.Post("/me/password", authH.ChangePassword)
			r.Get("/me/sessions", authH.ListSessions)
			r.Delete("/me/sessions/{sessionId}", authH.RevokeSession)
			r.Post("/me/sessions/revoke-others", authH.RevokeOtherSessions)
			r.Get("/me/mfa", authH.MFAStatus)
			r.Post("/me/mfa/enroll", authH.MFAEnroll)
			r.Post("/me/mfa/confirm", authH.MFAConfirm)
			r.Post("/me/mfa/disable", authH.MFADisable)
			r.Get("/orgs/me/audit-logs", auditH.List)

			r.Put("/orgs/me/paystack", credH.PutPaystack)
			r.Get("/orgs/me/paystack", credH.GetPaystack)
			r.Get("/orgs/me/payment-providers", credH.ListPaymentProviders)
			r.Put("/orgs/me/payment-providers/{provider}", credH.PutPaymentProvider)
			r.Patch("/orgs/me/payment-providers/{provider}", credH.PatchPaymentProvider)
			r.Put("/orgs/me/comms", credH.PutComms)
			r.Get("/orgs/me/comms", credH.GetComms)

			r.Get("/sites", fleetH.ListSites)
			r.Post("/sites", fleetH.CreateSite)
			r.Get("/sites/{siteId}", fleetH.GetSite)
			r.Put("/sites/{siteId}/branding", fleetH.PutSiteBranding)
			r.Post("/sites/{siteId}/media/{kind}", fleetH.PutSiteMedia)
			r.Get("/routers", fleetH.ListRouters)
			r.Post("/routers", fleetH.CreateRouter)
			r.Get("/routers/{routerId}", fleetH.GetRouter)
			r.Patch("/routers/{routerId}", fleetH.PatchRouter)
			r.Delete("/routers/{routerId}", fleetH.DeleteRouter)
			r.Post("/routers/{routerId}/admin-credentials/reveal", fleetH.RevealRouterAdmin)
			r.Post("/routers/{routerId}/admin-credentials/install", fleetH.InstallRouterAdmin)
			r.Post("/routers/{routerId}/bootstrap", fleetH.Bootstrap)
			r.Get("/routers/{routerId}/hardening-rsc", fleetH.HardeningPackScript)
			// EN-18: onboarding artifact metadata (kind/generation/superseded).
			r.Get("/routers/{routerId}/bootstrap-artifacts", fleetH.ListBootstrapArtifacts)
			r.Post("/routers/{routerId}/hardening-rsc", fleetH.HardeningPackScript)
			r.Get("/routers/{routerId}/devices", fleetH.ListDevices)
			r.Get("/routers/{routerId}/online-devices", fleetH.ListOnlineDevices)
			r.Post("/routers/{routerId}/devices", fleetH.RegisterDevice)
			r.Get("/routers/{routerId}/access-points", fleetH.ListAccessPoints)
			r.Post("/routers/{routerId}/access-points", fleetH.AddAccessPoint)
			r.Post("/routers/{routerId}/access-points/{apId}/install", fleetH.InstallAccessPoint)
			r.Post("/routers/{routerId}/access-points/{apId}/clear-bypass", fleetH.ClearAccessPointBypass)
			r.Delete("/routers/{routerId}/access-points/{apId}", fleetH.RemoveAccessPoint)
			r.Delete("/devices/{deviceId}", fleetH.RevokeDevice)
			r.Get("/routers/{routerId}/status", fleetH.GetRouterStatus)
			r.Get("/routers/{routerId}/metrics-enable-rsc", fleetH.MetricsEnableScript)
			r.Get("/routers/{routerId}/tether-enable-rsc", fleetH.TetherEnableScript)
			r.Get("/routers/{routerId}/reboot-rsc", fleetH.RebootScript)
			r.Get("/routers/{routerId}/setup-state", fleetH.GetSetupState)
			r.Get("/routers/{routerId}/interfaces", fleetH.ListInterfaces)
			r.Post("/routers/{routerId}/network-config", fleetH.ApplyNetworkConfig)
			r.Get("/routers/{routerId}/network-config/jobs/{jobId}", fleetH.GetConfigJob)
			r.Post("/routers/{routerId}/telemetry", fleetH.ReportTelemetry)
			r.Get("/routers/{routerId}/configuration", fleetH.GetStage2Wizard)
			r.Put("/routers/{routerId}/configuration", fleetH.PutStage2Spec)
			r.Post("/routers/{routerId}/configuration/preview", fleetH.PreviewStage2)
			r.Post("/routers/{routerId}/configuration/apply", fleetH.ApplyStage2Handler)
			r.Post("/routers/{routerId}/configuration/guest-verification", fleetH.VerifyStage2Guest)

			r.Get("/packages", pkgH.List)
			r.Post("/packages", pkgH.Create)
			r.Get("/packages/{packageId}", pkgH.Get)
			r.Patch("/packages/{packageId}", pkgH.Patch)
			r.Delete("/packages/{packageId}", pkgH.Delete)

			r.Get("/sessions", sessionH.List)
			r.Post("/sessions/{entitlementId}/kick", sessionH.Kick)
			r.Get("/support/cases", supportH.List)
			r.Post("/support/cases", supportH.Create)
			r.Get("/support/cases/{caseId}", supportH.Timeline)
			r.Post("/support/cases/{caseId}/events", supportH.Event)
			r.Post("/support/cases/{caseId}/credits", supportH.Credit)
			r.Post("/support/cases/{caseId}/retry-provision", supportH.RetryProvision)
			r.Post("/support/cases/{caseId}/disconnect", supportH.Disconnect)
			r.Post("/support/cases/{caseId}/release-reservation", supportH.ReleaseReservation)
			r.Post("/support/cases/{caseId}/transfer-device", supportH.TransferDevice)
			r.Post("/support/cases/{caseId}/retry-delivery", supportH.RetryDelivery)
			r.Post("/support/cases/{caseId}/replace-voucher", supportH.ReplaceVoucher)
			r.Post("/support/cases/{caseId}/refund-request", supportH.RequestRefund)
			r.Post("/support/cases/{caseId}/approvals", supportH.Approve)

			r.Get("/orgs/me/customer-accounts", accountH.AdminLookup)
			r.Put("/orgs/me/customer-account-settings", accountH.AdminChange)
			r.Post("/orgs/me/customer-accounts/{accountId}/support", accountH.AdminChange)
			r.Get("/customers", custH.List)
			r.Post("/customers", custH.Create)
			r.Get("/customers/{customerId}", custH.Get)
			r.Patch("/customers/{customerId}", custH.Patch)
			r.Get("/customers/{customerId}/entitlements", custH.Entitlements)
			r.Post("/customers/{customerId}/export", custH.Export)
			r.Post("/customers/{customerId}/erase", custH.Erase)

			r.Get("/entitlements", entH.List)
			r.Post("/entitlements/grant", entH.ManualGrant)
			r.Post("/entitlements/{id}/revoke", entH.Revoke)
			r.Post("/entitlements/{id}/extend", entH.Extend)
			r.Post("/entitlements/{id}/regenerate-credentials", entH.RegenerateCredentials)

			r.Get("/radius/radcheck", radiusOpsH.ListRadcheck)
			r.Get("/radius/radacct", radiusOpsH.ListRadacct)
			r.Get("/aaa/overview", radiusOpsH.Overview)

			r.Get("/payments/recent", payAdminH.ListRecent)
			r.Post("/payments/verify", payAdminH.VerifyPaystack)

			r.Get("/agents", agentH.List)
			r.Post("/agents", agentH.Create)
			r.Post("/agents/{agentId}/wallet/topup", agentH.TopUp)
			r.Post("/vouchers/batches", agentH.IssueOrgVouchers)
			r.Post("/vouchers/special", agentH.IssueSpecial)
			r.Get("/vouchers", agentH.ListVouchers)
			r.Get("/vouchers/{voucherId}", agentH.GetVoucher)
			r.Post("/vouchers/{voucherId}/void", agentH.VoidVoucher)
			r.Get("/voucher-batches/{batchId}/print", agentH.PrintBatch)

			r.Get("/expenses", reportH.ListExpenses)
			r.Post("/expenses", reportH.CreateExpense)
			r.Delete("/expenses/{expenseId}", reportH.VoidExpense)
			r.Get("/reports/pnl", reportH.PnL)
			r.Get("/reports/revenue", reportH.Revenue)
			r.Get("/finance/summary", financeH.Summary)
			r.Get("/finance/journals", financeH.Journal)
			r.Get("/finance/export", financeH.Export)
			r.Get("/finance/exceptions", financeH.Exceptions)
			r.Get("/finance/receipts", financeH.Receipts)
			r.Get("/finance/settlements", financeH.Settlements)
			r.Post("/finance/settlements", financeH.RecordSettlement)
			r.Post("/finance/bank-matches", financeH.MatchBank)
			r.Post("/finance/expense-payments", financeH.PayExpense)
			r.Post("/finance/period-closes", financeH.ClosePeriod)

			// Tenant billing for the JWT org. Not inside RequirePlatformAdmin:
			// that middleware is the operator console and would set the platform GUC.
			if cfg.PlatformBilling {
				platformbilling.MountMember(r, platformBillH)
			}
		})

		// Platform routes still accept plat. Not mounted with ForbidPlat.
		// The platform GUC is set only when the path is /v1/platform/*.
		r.Group(func(r chi.Router) {
			r.Use(middleware.Authenticate(tokenSvc))
			r.Use(middleware.RequireTyp("member"))
			r.Use(middleware.RequirePlatformAdmin())
			// A revoked or disabled admin loses access now, not at token expiry.
			r.Use(middleware.RequireLivePlatformRole(middleware.DBPlatformRoleLookup(pool)))
			r.Get("/activation/codes", activationH.List)
			r.With(middleware.RequirePlatformRole(platformAdminH.RoleDenied, middleware.PlatformRoleSuperadmin)).
				Post("/activation/codes", activationH.Mint)
			r.With(middleware.RequirePlatformRole(platformAdminH.RoleDenied, middleware.PlatformRoleSuperadmin)).
				Post("/activation/codes/{codeId}/void", activationH.Void)

			// Console routes; writes need the superadmin role.
			platformAdminH.Mount(r)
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

// apiCORS is credentialed. Origins stay an explicit list, and so do headers.
// A wildcard header list is illegal with AllowCredentials.
func apiCORS(origins []string) cors.Options {
	return cors.Options{
		AllowedOrigins: origins,
		AllowedMethods: []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders: []string{
			"Authorization",
			"Content-Type",
			"Accept",
			"X-Syntropy-Client",
			"X-Request-Id",
			"Idempotency-Key",
			"X-Customer-CSRF",
			"X-Handoff-Token",
			"X-Onboarding-Token",
			"X-Proof-Code",
		},
		ExposedHeaders:   []string{"X-Request-Id"},
		AllowCredentials: true,
		MaxAge:           300,
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
