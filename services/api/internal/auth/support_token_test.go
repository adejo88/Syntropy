package auth

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func TestParseAccessRejectsSupportShapedTokens(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	svc := NewTokenService(secret, secret, time.Hour, 24*time.Hour)
	userID := uuid.New()
	orgID := uuid.New()

	plat, _, err := svc.IssueAccessFull(userID, orgID, RoleOwner, "ops@example.com", "member", true)
	if err != nil {
		t.Fatal(err)
	}
	platClaims, err := svc.ParseAccess(plat)
	if err != nil || !platClaims.Plat || platClaims.Sup {
		t.Fatalf("platform token plat=%v sup=%v err=%v", platClaims.Plat, platClaims.Sup, err)
	}

	both := Claims{
		UserID: userID,
		OrgID:  orgID,
		Role:   RoleViewer,
		Typ:    "member",
		Plat:   true,
		Sup:    true,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "syntropy",
			Subject:   userID.String(),
			Audience:  jwt.ClaimStrings{"syntropy-api"},
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, both).SignedString(secret)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ParseAccess(signed); err == nil {
		t.Fatal("token with plat and sup was accepted")
	}

	ownerSup := both
	ownerSup.Role = RoleOwner
	ownerSup.Plat = false
	signed, err = jwt.NewWithClaims(jwt.SigningMethodHS256, ownerSup).SignedString(secret)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ParseAccess(signed); err == nil {
		t.Fatal("support token with a write role was accepted")
	}
}
