package authula

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/identity"
	"github.com/salanium/syntropy/services/api/migrations"
)

func TestUnlinkedLoginDoesNotInsertOnPostgres(t *testing.T) {
	pool := identityLinkDB(t)
	ctx := context.Background()
	var before int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM identity_links`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	client := &fakeClient{tokens: Tokens{Subject: "unlinked-subject", AccessToken: "a", Email: "unlinked@example.com"}}
	_, err := New(client, NewPGLinks(pool)).Login(ctx, identity.LoginCommand{
		Email: "unlinked@example.com", Password: "secret",
	})
	if !errors.Is(err, identity.ErrNotLinked) || client.signInN != 1 {
		t.Fatalf("err=%v signIn=%d", err, client.signInN)
	}
	var after int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM identity_links`).Scan(&after); err != nil || after != before {
		t.Fatalf("links before %d after %d err=%v", before, after, err)
	}

	var userID uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO users (email) VALUES ('linked@example.com') RETURNING id`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO identity_links (user_id, provider, subject) VALUES ($1, 'authula', 'linked-subject')`, userID); err != nil {
		t.Fatal(err)
	}
	links := NewPGLinks(pool)
	got, err := links.UserID(ctx, "linked-subject")
	if err != nil || got != userID {
		t.Fatalf("user %s err=%v", got, err)
	}
	linked, err := links.Linked(ctx, userID)
	if err != nil || !linked {
		t.Fatalf("linked %v err=%v", linked, err)
	}
	other, err := links.Linked(ctx, uuid.New())
	if err != nil || other {
		t.Fatalf("other linked %v err=%v", other, err)
	}
	if _, err = links.UserID(ctx, "missing"); !errors.Is(err, identity.ErrNotLinked) {
		t.Fatal(err)
	}
}

func identityLinkDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("FINANCE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("FINANCE_TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	if !strings.HasSuffix(admin.Config().ConnConfig.Database, "_test") {
		t.Fatal("requires disposable _test database")
	}
	if admin.Config().ConnConfig.Database == "syntropy" {
		t.Fatal("refusing database syntropy")
	}
	name := "idlink_" + strings.ReplaceAll(uuid.NewString(), "-", "") + "_test"
	if _, err = admin.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()); err != nil {
		t.Fatal(err)
	}
	cfg := admin.Config().Copy()
	cfg.ConnConfig.Database = name
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		if _, dropErr := admin.Exec(ctx, "DROP DATABASE "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)"); dropErr != nil {
			t.Error(dropErr)
		}
	})
	schema := `
		CREATE EXTENSION IF NOT EXISTS pgcrypto;
		CREATE EXTENSION IF NOT EXISTS citext;
		CREATE TABLE users (
			id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
			email citext NOT NULL UNIQUE
		);`
	if _, err = pool.Exec(ctx, schema); err != nil {
		t.Fatal(err)
	}
	up, err := migrations.FS.ReadFile("000083_identity_links.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, string(up)); err != nil {
		t.Fatal(err)
	}
	return pool
}
