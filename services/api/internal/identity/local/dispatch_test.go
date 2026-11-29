package local

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/identity"
)

func TestDispatcherRoutesByAlgAndIssuer(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	tokens := auth.NewTokenService(secret, secret, time.Minute, time.Hour)
	userID, orgID := uuid.New(), uuid.New()
	member, _, err := tokens.IssueAccessFull(userID, orgID, auth.RoleOwner, "owner@example.com", "member", false)
	if err != nil {
		t.Fatal(err)
	}
	agent, _, err := tokens.IssueAccessTyped(userID, orgID, auth.RoleViewer, "agent@example.com", "agent")
	if err != nil {
		t.Fatal(err)
	}
	supportClaims := auth.Claims{
		UserID: userID, OrgID: orgID, Role: auth.RoleViewer, Typ: "member", Sup: true,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer: "syntropy", Subject: userID.String(), Audience: jwt.ClaimStrings{"syntropy-api"},
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}
	support, err := jwt.NewWithClaims(jwt.SigningMethodHS256, supportClaims).SignedString(secret)
	if err != nil {
		t.Fatal(err)
	}
	localGate := &validateGate{next: New(auth.NewService(nil, tokens), tokens)}
	authulaGate := &validateGate{principal: identity.Principal{Provider: identity.ProviderAuthula, UserID: userID, Typ: "member"}}
	d := identity.NewDispatch(identity.DispatchConfig{
		Local: localGate, Authula: authulaGate,
		LocalIssuer: "syntropy", AuthulaIssuer: "authula-issuer",
	})
	ctx := context.Background()

	for _, tc := range []struct {
		name string
		raw  string
		typ  string
		sup  bool
	}{
		{name: "member", raw: member, typ: "member"},
		{name: "agent", raw: agent, typ: "agent"},
		{name: "support", raw: support, typ: "member", sup: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			beforeLocal, beforeAuthula := localGate.calls, authulaGate.calls
			got, err := d.ValidateAccess(ctx, tc.raw)
			if localGate.calls != beforeLocal+1 || authulaGate.calls != beforeAuthula {
				t.Fatalf("local calls %d authula calls %d", localGate.calls, authulaGate.calls)
			}
			if tc.name == "agent" {
				if err != nil || got.Typ != "agent" || got.UserID != userID || got.Provider != identity.ProviderLocal {
					t.Fatalf("principal %+v err=%v", got, err)
				}
				return
			}
			if !errors.Is(err, identity.ErrInvalidCredentials) {
				t.Fatalf("staff token err=%v principal %+v", err, got)
			}
		})
	}

	eddsa := signEdDSA(t, "authula-issuer")
	authulaGate.block = false
	localGate.block = true
	got, err := d.ValidateAccess(ctx, eddsa)
	if err != nil {
		t.Fatal(err)
	}
	if got.Provider != identity.ProviderAuthula || localGate.calls != 3 || authulaGate.calls != 1 {
		t.Fatalf("eddsa principal %+v local=%d authula=%d err=%v", got, localGate.calls, authulaGate.calls, err)
	}

	localGate.block = true
	authulaGate.block = true
	authulaGate.validateErr = identity.ErrProviderUnavailable
	authulaGate.block = false
	if _, err = d.ValidateAccess(ctx, eddsa); !errors.Is(err, identity.ErrProviderUnavailable) {
		t.Fatal(err)
	}
	if localGate.calls != 3 {
		t.Fatalf("unavailable fell through to ParseAccess, local calls %d", localGate.calls)
	}

	for _, raw := range []string{
		signHS(t, jwt.SigningMethodHS384, "syntropy"),
		signHS(t, jwt.SigningMethodHS256, "authula-issuer"),
		signEdDSA(t, "syntropy"),
		unsigned("none", "syntropy"),
		"",
	} {
		beforeL, beforeA := localGate.calls, authulaGate.calls
		localGate.block = true
		authulaGate.block = true
		if _, err = d.ValidateAccess(ctx, raw); err == nil || errors.Is(err, identity.ErrProviderUnavailable) {
			t.Fatalf("token accepted or marked unavailable: %v", err)
		}
		if localGate.calls != beforeL || authulaGate.calls != beforeA {
			t.Fatalf("wrong validator local %d->%d authula %d->%d", beforeL, localGate.calls, beforeA, authulaGate.calls)
		}
	}

	same := identity.NewDispatch(identity.DispatchConfig{
		Local: localGate, Authula: authulaGate, LocalIssuer: "syntropy", AuthulaIssuer: "syntropy",
	})
	if _, err = same.ValidateAccess(ctx, member); !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Fatal(err)
	}
}

func TestEdDSADoesNotReachParseAccessWhenAuthulaIsDown(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	tokens := auth.NewTokenService(secret, secret, time.Minute, time.Hour)
	localGate := &validateGate{next: New(auth.NewService(nil, tokens), tokens), block: true}
	d := identity.NewDispatch(identity.DispatchConfig{
		Local:       localGate,
		LocalIssuer: "syntropy", AuthulaIssuer: "authula-issuer",
	})
	_, err := d.ValidateAccess(context.Background(), signEdDSA(t, "authula-issuer"))
	if !errors.Is(err, identity.ErrProviderUnavailable) || localGate.calls != 0 {
		t.Fatalf("err=%v local=%d", err, localGate.calls)
	}
}

type validateGate struct {
	next        identity.Provider
	principal   identity.Principal
	validateErr error
	calls       int
	block       bool
}

func (g *validateGate) Login(ctx context.Context, cmd identity.LoginCommand) (identity.Session, error) {
	return g.next.Login(ctx, cmd)
}
func (g *validateGate) Refresh(ctx context.Context, cmd identity.RefreshCommand) (identity.Session, error) {
	return g.next.Refresh(ctx, cmd)
}
func (g *validateGate) Logout(ctx context.Context, refreshToken string) error {
	return g.next.Logout(ctx, refreshToken)
}
func (g *validateGate) ValidateAccess(ctx context.Context, raw string) (identity.Principal, error) {
	g.calls++
	if g.block {
		return identity.Principal{}, errors.New("wrong validator")
	}
	if g.next != nil {
		return g.next.ValidateAccess(ctx, raw)
	}
	if g.validateErr != nil {
		return identity.Principal{}, g.validateErr
	}
	return g.principal, nil
}
func (g *validateGate) SwitchOrganization(ctx context.Context, cmd identity.SwitchCommand) (identity.Session, error) {
	return g.next.SwitchOrganization(ctx, cmd)
}
func (g *validateGate) RevokeUser(ctx context.Context, userID uuid.UUID) error {
	return g.next.RevokeUser(ctx, userID)
}
func (g *validateGate) RevokeMembership(ctx context.Context, userID, orgID uuid.UUID) error {
	return g.next.RevokeMembership(ctx, userID, orgID)
}
func (g *validateGate) StartStepUp(ctx context.Context, cmd identity.StepUpCommand) (identity.StepUp, error) {
	return g.next.StartStepUp(ctx, cmd)
}
func (g *validateGate) VerifyStepUp(ctx context.Context, cmd identity.StepUpCommand) (identity.StepUp, error) {
	return g.next.VerifyStepUp(ctx, cmd)
}
func (g *validateGate) UserIDBySubject(ctx context.Context, subject string) (uuid.UUID, error) {
	return g.next.UserIDBySubject(ctx, subject)
}

func signEdDSA(t *testing.T, iss string) string {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodEdDSA, jwt.MapClaims{
		"iss": iss,
		"exp": time.Now().Add(time.Minute).Unix(),
	})
	signed, err := tok.SignedString(priv)
	if err != nil {
		t.Fatal(err)
	}
	return signed
}

func signHS(t *testing.T, method jwt.SigningMethod, iss string) string {
	t.Helper()
	tok := jwt.NewWithClaims(method, jwt.MapClaims{
		"iss": iss,
		"exp": time.Now().Add(time.Minute).Unix(),
	})
	signed, err := tok.SignedString([]byte("0123456789abcdef0123456789abcdef0123456789abcdef"))
	if err != nil {
		t.Fatal(err)
	}
	return signed
}

func unsigned(alg, iss string) string {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"` + alg + `","typ":"JWT"}`))
	payload := base64.RawURLEncoding.EncodeToString([]byte(`{"iss":"` + iss + `"}`))
	return header + "." + payload + "."
}

func TestUnsignedNoneDoesNotContainASignatureKey(t *testing.T) {
	if strings.Count(unsigned("none", "syntropy"), ".") != 2 {
		t.Fatal("malformed none token")
	}
}
