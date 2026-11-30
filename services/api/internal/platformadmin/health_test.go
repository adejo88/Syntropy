package platformadmin

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/platformhealth"
)

func TestPlatformHealthFromHeartbeats(t *testing.T) {
	adminPool, app := platformDB(t)
	ctx := context.Background()
	secret := []byte("0123456789abcdef0123456789abcdef")
	tokens := auth.NewTokenService(secret, secret, time.Hour, 24*time.Hour)
	router := platformRouter(NewHandler(app, tokens), tokens)
	home, uid := uuid.New(), uuid.New()
	if _, err := adminPool.Exec(ctx, `INSERT INTO organizations(id, name) VALUES ($1,'Health Home')`, home); err != nil {
		t.Fatal(err)
	}
	if _, err := adminPool.Exec(ctx, `INSERT INTO users(id, email, password_hash, is_platform_admin, platform_role) VALUES ($1,'health@example.test','x',true,'support')`, uid); err != nil {
		t.Fatal(err)
	}
	tok, _, _ := tokens.IssueAccessFull(uid, home, auth.RoleOwner, "health@example.test", "member", true)

	if err := platformhealth.ReportAPI(ctx, app); err != nil {
		t.Fatalf("api heartbeat as syntropy_app: %v", err)
	}
	if err := platformhealth.ReportWorker(ctx, adminPool); err != nil {
		t.Fatalf("worker heartbeat: %v", err)
	}
	if _, err := adminPool.Exec(ctx, `UPDATE platform_heartbeats SET reported_at = now() - interval '10 minutes' WHERE component = 'worker'`); err != nil {
		t.Fatal(err)
	}
	rec := getRec(router, "/v1/platform/health", tok)
	if rec.Code != 200 {
		t.Fatalf("health %d %s", rec.Code, rec.Body.String())
	}
	var out struct {
		DB         map[string]any `json:"db"`
		Components []struct {
			Component, Status string
			ReportedAt        time.Time `json:"reported_at"`
		} `json:"components"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	got := map[string]string{}
	for _, c := range out.Components {
		got[c.Component] = c.Status
	}
	if got["api"] != "ok" || got["worker"] != "stale" || got["outbox"] != "ok" || got["radius"] != "ok" || got["wireguard"] != "ok" {
		t.Fatalf("components %v", got)
	}
	if out.DB["status"] != "ok" {
		t.Fatalf("db %v", out.DB)
	}
}
