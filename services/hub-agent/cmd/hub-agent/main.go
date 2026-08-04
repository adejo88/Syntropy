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
	"github.com/salanium/syntropy/services/hub-agent/internal/coa"
	"github.com/salanium/syntropy/services/hub-agent/internal/peers"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	addr := env("SYNTROPY_HUB_AGENT_ADDR", ":8090")
	token := env("SYNTROPY_HUB_AGENT_TOKEN", "lab-hub-token-change-me")
	insecureLab := env("SYNTROPY_HUB_AGENT_INSECURE_LAB", "1") == "1"

	store := peers.NewStore()
	coaH := coa.NewHandler()
	peerH := peers.NewHandler(store)

	r := chi.NewRouter()
	r.Use(chimw.Recoverer)
	r.Use(chimw.RealIP)

	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok","component":"hub-agent"}`))
	})

	r.Route("/internal/v1", func(r chi.Router) {
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				if insecureLab {
					// Lab mode: still require shared token unless explicitly empty.
					if token != "" && req.Header.Get("X-Hub-Token") != token {
						http.Error(w, `{"error":{"code":"AUTH_UNAUTHORIZED","message":"invalid hub token"}}`, http.StatusUnauthorized)
						return
					}
					next.ServeHTTP(w, req)
					return
				}
				// Production path: expect mTLS at reverse proxy; still check token.
				if token == "" || req.Header.Get("X-Hub-Token") != token {
					http.Error(w, `{"error":{"code":"AUTH_UNAUTHORIZED","message":"invalid hub token"}}`, http.StatusUnauthorized)
					return
				}
				next.ServeHTTP(w, req)
			})
		})

		r.Get("/peers", peerH.List)
		r.Put("/peers/{publicKey}", peerH.Upsert)
		r.Delete("/peers/{publicKey}", peerH.Delete)
		r.Get("/peers/{publicKey}", peerH.Get)
		r.Post("/coa", coaH.Post)
	})

	srv := &http.Server{Addr: addr, Handler: r, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		slog.Info("syntropy edge hub-agent listening", "addr", addr, "insecure_lab", insecureLab, "component", "hub-agent")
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
