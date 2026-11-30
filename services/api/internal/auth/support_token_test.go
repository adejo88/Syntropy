package auth

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func TestSupportTokenShape(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	svc := NewTokenService(secret, secret, time.Hour, 24*time.Hour)
	userID := uuid.New()
	orgID := uuid.New()
	raw, exp, err := svc.IssueSupportAccess(userID, orgID, "ops@example.com")
	if err != nil {
		t.Fatal(err)
	}
	claims, err := svc.ParseAccess(raw)
	if err != nil {
		t.Fatal(err)
	}
	if claims.Plat || !claims.Sup || claims.Role != RoleViewer || claims.Typ != "member" || claims.OrgID != orgID {
		t.Fatalf("claims plat=%v sup=%v role=%s typ=%s org=%s", claims.Plat, claims.Sup, claims.Role, claims.Typ, claims.OrgID)
	}
	if CanWriteOrg(claims.Role) || CanManageMembers(claims.Role) || CanManageCredentials(claims.Role) {
		t.Fatal("support viewer must not write")
	}
	left := time.Until(exp)
	if left < 14*time.Minute || left > 16*time.Minute {
		t.Fatalf("support ttl %s, want 15 minutes", left)
	}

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
