package main

import (
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/salanium/syntropy/services/hub-agent/internal/authn"
	"github.com/salanium/syntropy/services/hub-agent/internal/coa"
	"github.com/salanium/syntropy/services/hub-agent/internal/peers"
	"github.com/salanium/syntropy/services/hub-agent/internal/ros"
	"github.com/salanium/syntropy/services/hub-agent/internal/wghost"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: logLevel(env("SYNTROPY_HUB_AGENT_LOG_LEVEL", "info"))}))
	slog.SetDefault(logger)

	addr := env("SYNTROPY_HUB_AGENT_ADDR", ":8090")
	// Platform PaaS (Railway, Heroku, etc.) inject PORT; prefer it when set.
	if p := strings.TrimSpace(os.Getenv("PORT")); p != "" {
		if !strings.HasPrefix(p, ":") {
			p = ":" + p
		}
		addr = p
	}
	token := env("SYNTROPY_HUB_AGENT_TOKEN", "")
	insecureLab := env("SYNTROPY_HUB_AGENT_INSECURE_LAB", "0") == "1"
	if authn.InsecureLabForbidden(insecureLab, env("SYNTROPY_ENV", "")) {
		slog.Error("SYNTROPY_HUB_AGENT_INSECURE_LAB=1 requires SYNTROPY_ENV=lab")
		os.Exit(1)
	}
	if authn.TokenForbidden(token, insecureLab) {
		slog.Error("hub-agent token is empty or a known placeholder; set SYNTROPY_HUB_AGENT_TOKEN")
		os.Exit(1)
	}
	persistPath := env("SYNTROPY_PEERS_PERSIST_PATH", "/var/lib/syntropy/hub-agent/peers.json")

	wgCfg := wghost.FromEnv()
	store := peers.NewStore(persistPath)
	// Re-apply persisted peers to host WG on startup
	if wgCfg.ApplyHost {
		for _, p := range store.List() {
			if err := wgCfg.ApplyPeer(p.PublicKey, p.AllowedIP, p.PersistentKeepalive); err != nil {
				slog.Warn("wg reapply peer on start", "peer", p.PublicKey, "error", err)
			}
		}
	}

	coaH := coa.NewHandler()
	peerH := peers.NewHandler(store, wgCfg)
	rosH := ros.NewHandler(insecureLab)

	r := chi.NewRouter()
	r.Use(chimw.Recoverer)
	r.Use(chimw.RealIP)

	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		st := wgCfg.GetStatus()
		_, _ = w.Write([]byte(`{"status":"ok","component":"hub-agent","wg_apply_host":` +
			boolJSON(wgCfg.ApplyHost) + `,"wg_interface_up":` + boolJSON(st.InterfaceUp) + `}`))
	})

	r.Route("/internal/v1", func(r chi.Router) {
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				if insecureLab {
					if token != "" && !authn.TokenMatch(req.Header.Get("X-Hub-Token"), token) {
						http.Error(w, `{"error":{"code":"AUTH_UNAUTHORIZED","message":"invalid hub token"}}`, http.StatusUnauthorized)
						return
					}
					next.ServeHTTP(w, req)
					return
				}
				if !authn.TokenMatch(req.Header.Get("X-Hub-Token"), token) {
					http.Error(w, `{"error":{"code":"AUTH_UNAUTHORIZED","message":"invalid hub token"}}`, http.StatusUnauthorized)
					return
				}
				next.ServeHTTP(w, req)
			})
		})

		// Preferred peer API: public_key in JSON body (base64 keys contain '/' which break path routes).
		r.Get("/peers", peerH.List)
		r.Put("/peers", peerH.UpsertBody)
		r.Post("/peers", peerH.UpsertBody)
		r.Delete("/peers", peerH.DeleteBody)
		// Legacy path routes (only work for keys without '/'); body still accepted for public_key override.
		r.Put("/peers/{publicKey}", peerH.UpsertPath)
		r.Delete("/peers/{publicKey}", peerH.DeletePath)
		r.Get("/peers/{publicKey}", peerH.Get)
		r.Get("/wg/status", peerH.WGStatus)
		r.Get("/wg/peers", peerH.WGPeers)
		r.Post("/coa", coaH.Post)
		r.Get("/ros/interfaces", rosH.ListInterfaces)
		r.Get("/ros/resource", rosH.Resource)
		r.Post("/ros/resource", rosH.Resource)
		// Typed structured-op execution (replaces raw RSC /ros/apply).
		r.Post("/ros/exec", rosH.Exec)
		// Legacy alias: 410 Gone pointing at /ros/exec.
		r.Post("/ros/apply", rosH.Apply)
	})

	srv := &http.Server{Addr: addr, Handler: r, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		slog.Info("syntropy edge hub-agent listening",
			"addr", addr,
			"insecure_lab", insecureLab,
			"wg_apply_host", wgCfg.ApplyHost,
			"wg_interface", wgCfg.Interface,
			"peers_persist", persistPath,
			"component", "hub-agent",
		)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("server", "error", err)
			os.Exit(1)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	_ = srv.Close()
}

func env(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

// logLevel maps SYNTROPY_HUB_AGENT_LOG_LEVEL to slog (debug|info|warn|error).
func logLevel(s string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

func boolJSON(b bool) string {
	if b {
		return "true"
	}
	return "false"
}
