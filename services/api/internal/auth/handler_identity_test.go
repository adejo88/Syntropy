package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/identity"
)

type identityStub struct {
	login   func(context.Context, identity.LoginCommand) (identity.Session, error)
	refresh func(context.Context, identity.RefreshCommand) (identity.Session, error)
}

func (s identityStub) Login(ctx context.Context, cmd identity.LoginCommand) (identity.Session, error) {
	return s.login(ctx, cmd)
}

func (s identityStub) Refresh(ctx context.Context, cmd identity.RefreshCommand) (identity.Session, error) {
	if s.refresh != nil {
		return s.refresh(ctx, cmd)
	}
	return identity.Session{}, identity.ErrInvalidRefresh
}

func (identityStub) Logout(context.Context, string) error { return nil }

func (identityStub) ValidateAccess(context.Context, string) (identity.Principal, error) {
	return identity.Principal{}, identity.ErrInvalidCredentials
}

func (identityStub) SwitchOrganization(context.Context, identity.SwitchCommand) (identity.Session, error) {
	return identity.Session{}, identity.ErrMemberInactive
}

func (identityStub) RevokeUser(context.Context, uuid.UUID) error { return nil }

func (identityStub) RevokeMembership(context.Context, uuid.UUID, uuid.UUID) error { return nil }

func (identityStub) StartStepUp(context.Context, identity.StepUpCommand) (identity.StepUp, error) {
	return identity.StepUp{}, identity.ErrStepUpUnsupported
}

func (identityStub) VerifyStepUp(context.Context, identity.StepUpCommand) (identity.StepUp, error) {
	return identity.StepUp{}, identity.ErrStepUpUnsupported
}

func (identityStub) UserIDBySubject(context.Context, string) (uuid.UUID, error) {
	return uuid.Nil, identity.ErrNotLinked
}

func TestLoginMapsIdentityMFARequired(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	h := NewHandler(NewService(nil, NewTokenService(secret, secret, time.Minute, time.Hour))).
		WithIdentity(identityStub{login: func(context.Context, identity.LoginCommand) (identity.Session, error) {
			return identity.Session{}, identity.ErrMFARequired
		}})
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/login",
		strings.NewReader(`{"email":"mfa-map@example.test","password":"correct-horse-battery"}`))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "198.51.100.77:1"
	rec := httptest.NewRecorder()
	h.Login(rec, req)
	if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "MFA_REQUIRED") {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
}

func TestLoginUsesIdentitySession(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	userID, orgID := uuid.New(), uuid.New()
	h := NewHandler(NewService(nil, NewTokenService(secret, secret, time.Minute, time.Hour))).
		WithIdentity(identityStub{login: func(context.Context, identity.LoginCommand) (identity.Session, error) {
			return identity.Session{
				AccessToken:  "access-from-provider",
				RefreshToken: "refresh-from-provider",
				ExpiresIn:    60,
				Principal: identity.Principal{
					Provider: identity.ProviderLocal,
					UserID:   userID,
					OrgID:    orgID,
					Role:     string(RoleOwner),
					Email:    "mapped@example.test",
				},
			}, nil
		}})
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/login",
		strings.NewReader(`{"email":"mapped@example.test","password":"correct-horse-battery"}`))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "198.51.100.78:1"
	rec := httptest.NewRecorder()
	h.Login(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "access-from-provider") {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
}

func TestLoginMapsProviderUnavailable(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	h := NewHandler(NewService(nil, NewTokenService(secret, secret, time.Minute, time.Hour))).
		WithIdentity(identityStub{login: func(context.Context, identity.LoginCommand) (identity.Session, error) {
			return identity.Session{}, identity.ErrProviderUnavailable
		}})
	for i := 0; i < 6; i++ {
		req := httptest.NewRequest(http.MethodPost, "/v1/auth/login",
			strings.NewReader(`{"email":"down@example.test","password":"correct-horse-battery"}`))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = "198.51.100.90:1"
		rec := httptest.NewRecorder()
		h.Login(rec, req)
		body := rec.Body.String()
		if rec.Code != http.StatusServiceUnavailable || !strings.Contains(body, "AUTH_PROVIDER_UNAVAILABLE") || !strings.Contains(body, "authentication provider unavailable") {
			t.Fatalf("status %d body %s", rec.Code, body)
		}
		if strings.Contains(body, "dial") || strings.Contains(body, "correct-horse-battery") {
			t.Fatalf("body leaked %s", body)
		}
	}
}

func TestRefreshMapsProviderUnavailable(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	const refresh = "refresh-token-value"
	h := NewHandler(NewService(nil, NewTokenService(secret, secret, time.Minute, time.Hour))).
		WithIdentity(identityStub{refresh: func(context.Context, identity.RefreshCommand) (identity.Session, error) {
			return identity.Session{}, identity.ErrProviderUnavailable
		}})
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/refresh",
		strings.NewReader(`{"refresh_token":"`+refresh+`"}`))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "198.51.100.91:1"
	rec := httptest.NewRecorder()
	h.Refresh(rec, req)
	body := rec.Body.String()
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(body, "AUTH_PROVIDER_UNAVAILABLE") || !strings.Contains(body, "authentication provider unavailable") {
		t.Fatalf("status %d body %s", rec.Code, body)
	}
	if strings.Contains(body, refresh) || strings.Contains(body, "dial") {
		t.Fatalf("body leaked %s", body)
	}
}
