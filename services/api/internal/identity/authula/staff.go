package authula

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/identity"
)

// passwordAccounts updates one Authula password and ends that subject's sessions.
type passwordAccounts interface {
	ReplacePassword(ctx context.Context, subject, password string) error
	EndSubject(ctx context.Context, subject string) error
	EnsureAccount(ctx context.Context, email, password string) (string, error)
}

// StaffPassword updates the linked Authula password after Syntropy has accepted
// a new plaintext password, then ends that subject's sessions. An unlinked
// Syntropy user is provisioned and bound. The Authula user is not deleted.
type StaffPassword struct {
	Accounts passwordAccounts
	Links    identity.LinkDirectory
	Binder   identity.LinkBinder
	Sessions interface {
		DeleteUser(ctx context.Context, userID uuid.UUID) error
	}
}

// Replace stores the plaintext as an Authula Argon2id password and revokes
// that subject's sessions. A bcrypt hash is not copied.
func (p StaffPassword) Replace(ctx context.Context, userID uuid.UUID, email, password string) error {
	if p.Links == nil || p.Accounts == nil || strings.TrimSpace(password) == "" || strings.TrimSpace(email) == "" {
		return identity.ErrProviderUnavailable
	}
	linked, err := p.Links.Linked(ctx, userID)
	if err != nil {
		return err
	}
	var subject string
	if !linked {
		if p.Binder == nil {
			return identity.ErrProviderUnavailable
		}
		subject, err = p.Accounts.EnsureAccount(ctx, email, password)
		if err != nil {
			return err
		}
		if err = p.Binder.Bind(ctx, userID, subject); err != nil {
			return err
		}
	} else {
		subject, err = p.Links.Subject(ctx, userID)
		if err != nil {
			return err
		}
		if err = p.Accounts.ReplacePassword(ctx, subject, password); err != nil {
			return err
		}
	}
	if err = p.Accounts.EndSubject(ctx, subject); err != nil {
		return err
	}
	if p.Sessions == nil {
		return nil
	}
	return p.Sessions.DeleteUser(ctx, userID)
}
