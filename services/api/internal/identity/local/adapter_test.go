package local

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/identity"
)

func TestValidateAccessAcceptsAgentTokens(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	tokens := auth.NewTokenService(secret, secret, time.Minute, time.Hour)
	adp := New(auth.NewService(nil, tokens), tokens)
	userID, orgID := uuid.New(), uuid.New()

	member, _, err := tokens.IssueAccessFull(userID, orgID, auth.RoleOwner, "owner@example.com", "member", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = adp.ValidateAccess(context.Background(), member); !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Fatalf("member token: %v", err)
	}

	agent, _, err := tokens.IssueAccessTyped(userID, orgID, auth.RoleViewer, "agent@example.com", "agent")
	if err != nil {
		t.Fatal(err)
	}
	got, err := adp.ValidateAccess(context.Background(), agent)
	if err != nil {
		t.Fatal(err)
	}
	if got.Typ != "agent" || got.Plat || got.Sup || got.Provider != identity.ProviderLocal {
		t.Fatalf("agent principal %+v", got)
	}

	other := jwt.NewWithClaims(jwt.SigningMethodHS384, jwt.MapClaims{
		"sub": userID.String(),
		"exp": time.Now().Add(time.Minute).Unix(),
	})
	signed, err := other.SignedString(secret)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = adp.ValidateAccess(context.Background(), signed); err == nil {
		t.Fatal("HS384 token was accepted")
	}
}

func TestLogoutEmptyAndUnsupportedCalls(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	tokens := auth.NewTokenService(secret, secret, time.Minute, time.Hour)
	adp := New(auth.NewService(nil, tokens), tokens)
	ctx := context.Background()
	if err := adp.Logout(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := adp.UserIDBySubject(ctx, "authula-subject"); !errors.Is(err, identity.ErrNotLinked) {
		t.Fatalf("subject: %v", err)
	}
	if _, err := adp.StartStepUp(ctx, identity.StepUpCommand{}); !errors.Is(err, identity.ErrStepUpUnsupported) {
		t.Fatalf("start step-up: %v", err)
	}
	if _, err := adp.VerifyStepUp(ctx, identity.StepUpCommand{}); !errors.Is(err, identity.ErrStepUpUnsupported) {
		t.Fatalf("verify step-up: %v", err)
	}
	if err := adp.RevokeUser(ctx, uuid.New()); err != nil {
		t.Fatal(err)
	}
	if err := adp.RevokeMembership(ctx, uuid.New(), uuid.New()); err != nil {
		t.Fatal(err)
	}
}

func TestStaffSessionMethodsFailClosed(t *testing.T) {
	adp := New(nil, nil)
	ctx := context.Background()
	if _, err := adp.Login(ctx, identity.LoginCommand{Email: "a@example.com", Password: "secret"}); !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Fatalf("login: %v", err)
	}
	if _, err := adp.Refresh(ctx, identity.RefreshCommand{RefreshToken: "refresh"}); !errors.Is(err, identity.ErrInvalidRefresh) {
		t.Fatalf("refresh: %v", err)
	}
	if _, err := adp.SwitchOrganization(ctx, identity.SwitchCommand{}); !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Fatalf("switch: %v", err)
	}
}
