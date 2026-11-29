package platformadmin

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/identity"
)

type recordingPassword struct {
	userID   uuid.UUID
	email    string
	password string
	err      error
	calls    int
}

func (r *recordingPassword) Replace(_ context.Context, userID uuid.UUID, email, password string) error {
	r.calls++
	r.userID = userID
	r.email = email
	r.password = password
	return r.err
}

func TestCompleteSetupReplacesLinkedPassword(t *testing.T) {
	admin, app := platformDB(t)
	ctx := context.Background()
	userID := uuid.New()
	email := userID.String() + "@setup-sync.test"
	raw, tokenHash, err := newSetupToken()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, `
		INSERT INTO users (id, email, status, setup_token_hash, setup_token_expires_at)
		VALUES ($1, $2, 'active', $3, $4)`,
		userID, email, tokenHash, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	tokenLeft := func() bool {
		t.Helper()
		var n int
		if err := admin.QueryRow(ctx, `SELECT count(*) FROM users WHERE id = $1 AND setup_token_hash IS NOT NULL`, userID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n == 1
	}
	if err := completeSetup(ctx, app, raw, "new-password-1", nil); !errors.Is(err, identity.ErrProviderUnavailable) || !tokenLeft() {
		t.Fatalf("nil sync err=%v token=%v", err, tokenLeft())
	}
	sync := &recordingPassword{err: identity.ErrProviderUnavailable}
	if err := completeSetup(ctx, app, raw, "new-password-1", sync); !errors.Is(err, identity.ErrProviderUnavailable) || sync.calls != 1 || sync.password != "new-password-1" || !tokenLeft() {
		t.Fatalf("failed sync calls=%d err=%v token=%v", sync.calls, err, tokenLeft())
	}
	sync.err = nil
	if err := completeSetup(ctx, app, raw, "new-password-1", sync); err != nil || sync.calls != 2 || sync.userID != userID || sync.email != email || strings.HasPrefix(sync.password, "$2") || tokenLeft() {
		t.Fatalf("sync calls=%d email=%s prefix=%t token=%v err=%v", sync.calls, sync.email, strings.HasPrefix(sync.password, "$2"), tokenLeft(), err)
	}
	if err := completeSetup(ctx, app, raw, "new-password-9", sync); !errors.Is(err, ErrInvalidToken) {
		t.Fatal(err)
	}
}

// The token clear locks the user row. The link insert has a foreign key to
// that row, so it has to run on the same transaction. A second pool connection
// waits until the client gives up.
func TestCompleteSetupLinkInsertJoinsTheTokenTransaction(t *testing.T) {
	admin, app := platformDB(t)
	ctx := context.Background()
	userID := uuid.New()
	raw, tokenHash, err := newSetupToken()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, `
		INSERT INTO users (id, email, status, setup_token_hash, setup_token_expires_at)
		VALUES ($1, $2, 'active', $3, $4)`,
		userID, userID.String()+"@setup-lock.test", tokenHash, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	sync := &txLink{}
	lockCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := completeSetup(lockCtx, app, raw, "new-password-1", sync); err != nil {
		t.Fatal(err)
	}
	if !sync.joined {
		t.Fatal("password replace did not join the setup transaction")
	}
	var n int
	if err := admin.QueryRow(ctx, `SELECT count(*) FROM identity_links WHERE user_id = $1 AND subject = 'setup-lock-subject'`, userID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("links=%d err=%v", n, err)
	}
}

type txLink struct {
	joined bool
}

func (l *txLink) Replace(ctx context.Context, userID uuid.UUID, _, _ string) error {
	db, ok := identity.DBFrom(ctx)
	if !ok {
		return errors.New("link insert left the setup transaction")
	}
	l.joined = true
	_, err := db.Exec(ctx, `
		INSERT INTO identity_links (user_id, provider, subject)
		VALUES ($1, 'authula', 'setup-lock-subject')`, userID)
	return err
}
