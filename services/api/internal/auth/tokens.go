package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// Claims are access-token claims (KD-HLD-17).
type Claims struct {
	UserID uuid.UUID `json:"sub_uuid"`
	OrgID  uuid.UUID `json:"org_id"`
	Role   Role      `json:"role"`
	Typ    string    `json:"typ"`
	Email  string    `json:"email"`
	// Plat marks a platform admin — an operator of the deployment itself,
	// not a member role inside a tenant. Absent/false on every other token.
	Plat bool `json:"plat,omitempty"`
	// Sup marks a read-only support session. It is never set with Plat.
	// Absent on older tokens, which are not support sessions.
	Sup bool `json:"sup,omitempty"`
	jwt.RegisteredClaims
}

// SupportAccessTTL is the lifetime of a support session. There is no refresh.
const SupportAccessTTL = 15 * time.Minute

// TokenService issues and parses member JWTs.
type TokenService struct {
	accessSecret  []byte
	refreshSecret []byte
	accessTTL     time.Duration
	refreshTTL    time.Duration
	issuer        string
	audience      string
}

// NewTokenService constructs a TokenService.
func NewTokenService(accessSecret, refreshSecret []byte, accessTTL, refreshTTL time.Duration) *TokenService {
	return &TokenService{
		accessSecret:  accessSecret,
		refreshSecret: refreshSecret,
		accessTTL:     accessTTL,
		refreshTTL:    refreshTTL,
		issuer:        "syntropy",
		audience:      "syntropy-api",
	}
}

// WithIssuerAudience sets JWT iss/aud (RFC 8725).
func (s *TokenService) WithIssuerAudience(iss, aud string) *TokenService {
	if iss != "" {
		s.issuer = iss
	}
	if aud != "" {
		s.audience = aud
	}
	return s
}

// AccessTTL returns configured access TTL.
func (s *TokenService) AccessTTL() time.Duration { return s.accessTTL }

// RefreshTTL returns configured refresh TTL.
func (s *TokenService) RefreshTTL() time.Duration { return s.refreshTTL }

// IssueAccess creates a signed member access JWT.
func (s *TokenService) IssueAccess(userID, orgID uuid.UUID, role Role, email string) (string, time.Time, error) {
	return s.IssueAccessTyped(userID, orgID, role, email, "member")
}

// IssueAccessTyped creates a signed JWT with explicit typ (member|agent).
// Agent principals are never platform admins; member tokens carry plat when
// the issuing service says the user is one.
func (s *TokenService) IssueAccessTyped(userID, orgID uuid.UUID, role Role, email, typ string) (string, time.Time, error) {
	return s.IssueAccessFull(userID, orgID, role, email, typ, false)
}

// IssueAccessFull creates a signed JWT with explicit typ and platform flag.
// Support is not set here. A token never carries both plat and sup.
func (s *TokenService) IssueAccessFull(userID, orgID uuid.UUID, role Role, email, typ string, plat bool) (string, time.Time, error) {
	if typ == "" {
		typ = "member"
	}
	exp := time.Now().UTC().Add(s.accessTTL)
	claims := Claims{
		UserID: userID,
		OrgID:  orgID,
		Role:   role,
		Typ:    typ,
		Email:  email,
		Plat:   plat && typ == "member",
		Sup:    false,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    s.issuer,
			Subject:   userID.String(),
			Audience:  jwt.ClaimStrings{s.audience},
			ExpiresAt: jwt.NewNumericDate(exp),
			IssuedAt:  jwt.NewNumericDate(time.Now().UTC()),
			ID:        uuid.NewString(),
		},
	}
	return s.signAccess(claims)
}

// IssueSupportAccess mints a 15-minute viewer token for one organization.
// plat is false, sup is true, and no refresh token is issued.
func (s *TokenService) IssueSupportAccess(userID, orgID uuid.UUID, email string) (string, time.Time, error) {
	if userID == uuid.Nil || orgID == uuid.Nil {
		return "", time.Time{}, fmt.Errorf("support token requires user and org")
	}
	exp := time.Now().UTC().Add(SupportAccessTTL)
	claims := Claims{
		UserID: userID,
		OrgID:  orgID,
		Role:   SupportSessionRole(),
		Typ:    "member",
		Email:  email,
		Plat:   false,
		Sup:    true,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    s.issuer,
			Subject:   userID.String(),
			Audience:  jwt.ClaimStrings{s.audience},
			ExpiresAt: jwt.NewNumericDate(exp),
			IssuedAt:  jwt.NewNumericDate(time.Now().UTC()),
			ID:        uuid.NewString(),
		},
	}
	return s.signAccess(claims)
}

func (s *TokenService) signAccess(claims Claims) (string, time.Time, error) {
	if claims.Plat && claims.Sup {
		return "", time.Time{}, fmt.Errorf("plat and sup cannot both be set")
	}
	if claims.Sup {
		claims.Plat = false
		claims.Role = SupportSessionRole()
		claims.Typ = "member"
	}
	exp := time.Time{}
	if claims.ExpiresAt != nil {
		exp = claims.ExpiresAt.Time
	}
	t := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := t.SignedString(s.accessSecret)
	if err != nil {
		return "", time.Time{}, err
	}
	return signed, exp, nil
}

// ParseAccess validates a member or agent access token.
func (s *TokenService) ParseAccess(raw string) (*Claims, error) {
	opts := []jwt.ParserOption{jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()})}
	if s.issuer != "" {
		opts = append(opts, jwt.WithIssuer(s.issuer))
	}
	if s.audience != "" {
		opts = append(opts, jwt.WithAudience(s.audience))
	}
	tok, err := jwt.ParseWithClaims(raw, &Claims{}, func(t *jwt.Token) (any, error) {
		if t.Method != jwt.SigningMethodHS256 {
			return nil, fmt.Errorf("unexpected signing method")
		}
		return s.accessSecret, nil
	}, opts...)
	if err != nil {
		return nil, err
	}
	claims, ok := tok.Claims.(*Claims)
	if !ok || !tok.Valid {
		return nil, fmt.Errorf("invalid token")
	}
	if claims.Typ != "member" && claims.Typ != "agent" {
		return nil, fmt.Errorf("wrong token type")
	}
	if claims.Plat && claims.Sup {
		return nil, fmt.Errorf("invalid token")
	}
	if claims.Sup && (claims.Role != RoleViewer || claims.Typ != "member") {
		return nil, fmt.Errorf("invalid token")
	}
	return claims, nil
}

// NewRefreshToken creates an opaque refresh token and its hash for storage.
func NewRefreshToken() (raw string, hash []byte, err error) {
	b := make([]byte, 32)
	if _, err = rand.Read(b); err != nil {
		return "", nil, err
	}
	raw = base64.RawURLEncoding.EncodeToString(b)
	sum := sha256.Sum256([]byte(raw))
	return raw, sum[:], nil
}

// HashRefreshToken hashes a presented refresh token.
func HashRefreshToken(raw string) []byte {
	sum := sha256.Sum256([]byte(raw))
	return sum[:]
}
