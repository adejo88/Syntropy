package migrations

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestIdentityLinks(t *testing.T) {
	p := migratedTestDB(t)
	ctx := context.Background()
	if table := relation(t, p, "public.identity_links"); table == "" {
		t.Fatal("identity_links missing")
	}

	userA := insertLinkUser(t, p, "link-a@example.com")
	userB := insertLinkUser(t, p, "link-b@example.com")
	if _, err := p.Exec(ctx, `INSERT INTO identity_links (user_id, provider, subject) VALUES ($1, 'authula', 'subject-a')`, userA); err != nil {
		t.Fatal(err)
	}
	_, err := p.Exec(ctx, `INSERT INTO identity_links (user_id, provider, subject) VALUES ($1, 'authula', 'subject-b')`, userA)
	if constraint(err) != "identity_links_provider_user_id_key" {
		t.Fatalf("second link for one user: %v", err)
	}
	_, err = p.Exec(ctx, `INSERT INTO identity_links (user_id, provider, subject) VALUES ($1, 'authula', 'subject-a')`, userB)
	if constraint(err) != "identity_links_provider_subject_key" {
		t.Fatalf("two users for one subject: %v", err)
	}
	_, err = p.Exec(ctx, `INSERT INTO users (email) VALUES ('link-a@example.com')`)
	if constraint(err) != "users_email_unique" {
		t.Fatalf("email uniqueness: %v", err)
	}

	var users, links int
	if err := p.QueryRow(ctx, `SELECT count(*) FROM users WHERE email IN ('link-a@example.com', 'link-b@example.com')`).Scan(&users); err != nil || users != 2 {
		t.Fatalf("users %d err=%v", users, err)
	}
	if err := p.QueryRow(ctx, `SELECT count(*) FROM identity_links`).Scan(&links); err != nil || links != 1 {
		t.Fatalf("links %d err=%v", links, err)
	}

	script, err := FS.ReadFile("000083_identity_links.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = p.Exec(ctx, string(script)); err != nil {
		t.Fatal(err)
	}
	if table := relation(t, p, "public.identity_links"); table != "" {
		t.Fatalf("down left %s", table)
	}
	_, err = p.Exec(ctx, `INSERT INTO users (email) VALUES ('link-a@example.com')`)
	if constraint(err) != "users_email_unique" {
		t.Fatalf("email uniqueness after down: %v", err)
	}
}

func insertLinkUser(t *testing.T, p *pgxpool.Pool, email string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	err := p.QueryRow(context.Background(), `INSERT INTO users (email) VALUES ($1) RETURNING id`, email).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func relation(t *testing.T, p *pgxpool.Pool, name string) string {
	t.Helper()
	var table string
	if err := p.QueryRow(context.Background(), `SELECT COALESCE(to_regclass($1)::text, '')`, name).Scan(&table); err != nil {
		t.Fatal(err)
	}
	return table
}

func constraint(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return pgErr.ConstraintName
	}
	return ""
}
