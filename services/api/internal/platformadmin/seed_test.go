package platformadmin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/salanium/syntropy/services/api/internal/auth"
)

func TestSeedFR58(t *testing.T) {
	adminPool, _ := platformDB(t)
	ctx := context.Background()
	var orgsBefore, usersBefore int
	_ = adminPool.QueryRow(ctx, `SELECT (SELECT count(*) FROM organizations), (SELECT count(*) FROM users)`).Scan(&orgsBefore, &usersBefore)

	if _, err := Seed(ctx, adminPool, SeedConfig{Email: "nobody@example.test"}); !errors.Is(err, ErrSeedUnknownEmail) {
		t.Fatalf("unknown email: %v", err)
	}
	var orgsAfter, usersAfter int
	_ = adminPool.QueryRow(ctx, `SELECT (SELECT count(*) FROM organizations), (SELECT count(*) FROM users)`).Scan(&orgsAfter, &usersAfter)
	if orgsAfter != orgsBefore || usersAfter != usersBefore {
		t.Fatalf("seed wrote rows: orgs %d->%d users %d->%d", orgsBefore, orgsAfter, usersBefore, usersAfter)
	}
	if url, err := Seed(ctx, adminPool, SeedConfig{}); err != nil || url != "" {
		t.Fatalf("empty email: %q %v", url, err)
	}

	id := uuid.New()
	if _, err := adminPool.Exec(ctx, `INSERT INTO users(id, email, password_hash, setup_token_hash) VALUES ($1,'first@example.test','x','pending')`, id); err != nil {
		t.Fatal(err)
	}
	url, err := Seed(ctx, adminPool, SeedConfig{Email: "First@Example.test"})
	if err != nil || !strings.HasPrefix(url, "https://admin.syntropy.com.ng/platform/setup?t=") {
		t.Fatalf("setup url %q %v", url, err)
	}
	var isAdmin bool
	var role string
	if err := adminPool.QueryRow(ctx, `SELECT is_platform_admin, platform_role FROM users WHERE id=$1`, id).Scan(&isAdmin, &role); err != nil || !isAdmin || role != "superadmin" {
		t.Fatalf("promotion %v %s %v", isAdmin, role, err)
	}
	var n int
	if err := adminPool.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE action='platform.admin_seed' AND entity_id=$1`, id).Scan(&n); err != nil || n != 1 {
		t.Fatalf("seed audit %d %v", n, err)
	}
	// The token works once in the console setup flow.
	raw := strings.TrimPrefix(url, "https://admin.syntropy.com.ng/platform/setup?t=")
	if err := CompleteSetup(ctx, adminPool, raw, "a-long-enough-password"); err != nil {
		t.Fatalf("complete setup: %v", err)
	}
	// Set up and promoted: nothing more to do, no new link.
	if url, err := Seed(ctx, adminPool, SeedConfig{Email: "first@example.test", ConsoleBase: "https://console.test"}); err != nil || url != "" {
		t.Fatalf("idempotent rerun %q %v", url, err)
	}
}

func TestOrgMembersList(t *testing.T) {
	adminPool, app := platformDB(t)
	ctx := context.Background()
	secret := []byte("0123456789abcdef0123456789abcdef")
	tokens := auth.NewTokenService(secret, secret, time.Hour, 24*time.Hour)
	router := platformRouter(NewHandler(app, tokens), tokens)
	home, org := uuid.New(), uuid.New()
	adminID, owner, member := uuid.New(), uuid.New(), uuid.New()
	for _, q := range []string{
		`INSERT INTO organizations(id, name) VALUES ('` + home.String() + `','Home'),('` + org.String() + `','Members Org')`,
		`INSERT INTO users(id, email, password_hash, is_platform_admin, platform_role) VALUES
			('` + adminID.String() + `','pa@example.test','x',true,'support'),
			('` + owner.String() + `','owner@example.test','x',false,NULL),('` + member.String() + `','member@example.test','x',false,NULL)`,
		`INSERT INTO org_members(org_id, user_id, role, status, joined_at) VALUES
			('` + home.String() + `','` + adminID.String() + `','owner','active',now()),
			('` + org.String() + `','` + owner.String() + `','owner','active',now()),
			('` + org.String() + `','` + member.String() + `','admin','active',now())`,
	} {
		if _, err := adminPool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	tok, _, err := tokens.IssueAccessFull(adminID, home, auth.RoleOwner, "pa@example.test", "member", true)
	if err != nil {
		t.Fatal(err)
	}
	rec := getRec(router, "/v1/platform/orgs/"+org.String()+"/members", tok)
	var body struct {
		Members []OrgMember `json:"members"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &body) != nil || len(body.Members) != 2 || body.Members[0].Role != "owner" {
		t.Fatalf("members: %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "password") {
		t.Fatal("members leaks password fields")
	}
	// Outside a platform request the guard refuses the definer.
	var n int
	if err := app.QueryRow(ctx, `SELECT count(*) FROM platform_org_members($1)`, org).Scan(&n); err == nil {
		t.Fatal("platform_org_members ran without the platform GUC")
	}
}
