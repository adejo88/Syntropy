package authula

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/identity"
)

type fakeAccounts struct {
	password string
	subject  string
	ended    string
	alive    map[string]bool
	err      error
}

func (f *fakeAccounts) EnsureAccount(_ context.Context, email, password string) (string, error) {
	if strings.HasPrefix(password, "$2") {
		return "", errors.New("bcrypt hash copied")
	}
	f.password = password
	f.subject = "ensured-" + email
	return f.subject, nil
}

func (f *fakeAccounts) ReplacePassword(_ context.Context, subject, password string) error {
	if f.err != nil {
		return f.err
	}
	if strings.HasPrefix(password, "$2") {
		return errors.New("bcrypt hash copied")
	}
	f.subject = subject
	f.password = password
	return nil
}

func (f *fakeAccounts) EndSubject(_ context.Context, subject string) error {
	f.ended = subject
	f.alive = map[string]bool{}
	return nil
}

func (f *fakeAccounts) signIn(password, refresh string) error {
	if f.password != password {
		return identity.ErrInvalidCredentials
	}
	if refresh != "" && !f.alive[refresh] {
		return identity.ErrInvalidRefresh
	}
	return nil
}

type memRows struct {
	loads map[string]identity.StaffSession
}

func (m *memRows) DeleteUser(_ context.Context, userID uuid.UUID) error {
	for id, row := range m.loads {
		if row.UserID == userID {
			delete(m.loads, id)
		}
	}
	return nil
}

func TestReplacePasswordRejectsTheOldPassword(t *testing.T) {
	userID := uuid.New()
	const oldPassword = "old-password-1"
	const newPassword = "new-password-1"
	accounts := &fakeAccounts{password: oldPassword, alive: map[string]bool{"refresh-1": true}}
	rows := &memRows{loads: map[string]identity.StaffSession{
		"sess-1": {SessionID: "sess-1", UserID: userID, OrgID: uuid.New(), Role: "owner"},
	}}
	sync := StaffPassword{
		Accounts: accounts,
		Links:    &memDirectory{bySubject: map[string]uuid.UUID{"subject-1": userID}},
		Sessions: rows,
	}
	if err := sync.Replace(context.Background(), userID, "owner@example.com", newPassword); err != nil {
		t.Fatal(err)
	}
	if accounts.subject != "subject-1" || accounts.password != newPassword || accounts.ended != "subject-1" {
		t.Fatalf("accounts %+v", accounts)
	}
	if err := accounts.signIn(oldPassword, ""); !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Fatal(err)
	}
	if err := accounts.signIn(newPassword, ""); err != nil {
		t.Fatal(err)
	}
	if err := accounts.signIn(newPassword, "refresh-1"); !errors.Is(err, identity.ErrInvalidRefresh) {
		t.Fatal(err)
	}
	if _, ok := rows.loads["sess-1"]; ok {
		t.Fatal("identity session remained")
	}

	unlinked := StaffPassword{Accounts: accounts, Links: &memDirectory{}}
	accounts.password = oldPassword
	if err := unlinked.Replace(context.Background(), uuid.New(), "owner@example.com", newPassword); !errors.Is(err, identity.ErrProviderUnavailable) || accounts.password != oldPassword {
		t.Fatalf("unlinked changed the password: %v %q", err, accounts.password)
	}
}

func TestReplaceUnlinkedProvisionsAndBinds(t *testing.T) {
	userID := uuid.New()
	accounts := &fakeAccounts{}
	dir := &memDirectory{}
	sync := StaffPassword{Accounts: accounts, Links: dir, Binder: dir, Sessions: &memRows{}}
	if err := sync.Replace(context.Background(), userID, "new@example.com", "plain-password-1"); err != nil {
		t.Fatal(err)
	}
	if accounts.password != "plain-password-1" || strings.HasPrefix(accounts.password, "$2") || accounts.ended != "ensured-new@example.com" {
		t.Fatalf("accounts %+v", accounts)
	}
	linked, err := dir.Linked(context.Background(), userID)
	if err != nil || !linked {
		t.Fatalf("linked %v err=%v", linked, err)
	}
}
