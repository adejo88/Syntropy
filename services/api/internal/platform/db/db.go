package db

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/platform/middleware"
)

// Connect opens a pgx pool with sensible defaults.
func Connect(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	cfg.MaxConns = 10
	cfg.MinConns = 1
	cfg.MaxConnLifetime = time.Hour
	cfg.HealthCheckPeriod = 30 * time.Second
	cfg.BeforeAcquire = setTenantGUCs
	cfg.AfterRelease = clearTenantGUCs

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect database: %w", err)
	}
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return pool, nil
}

// setTenantGUCs copies the server-side org (JWT or a definer result) onto the
// session. It never reads a client body field. syntropy.platform_admin is set
// only when the handler was marked for /v1/platform/*.
func setTenantGUCs(ctx context.Context, conn *pgx.Conn) bool {
	org := ""
	if id, ok := middleware.OrgID(ctx); ok {
		org = id.String()
	}
	if _, err := conn.Exec(ctx, `SELECT set_config('syntropy.org_id', $1, false)`, org); err != nil {
		return false
	}
	plat := ""
	if middleware.PlatformAdmin(ctx) {
		plat = "on"
	}
	if _, err := conn.Exec(ctx, `SELECT set_config('syntropy.platform_admin', $1, false)`, plat); err != nil {
		return false
	}
	return true
}

func clearTenantGUCs(conn *pgx.Conn) bool {
	ctx := context.Background()
	if _, err := conn.Exec(ctx, `SELECT set_config('syntropy.org_id', '', false)`); err != nil {
		return false
	}
	if _, err := conn.Exec(ctx, `SELECT set_config('syntropy.platform_admin', '', false)`); err != nil {
		return false
	}
	return true
}
