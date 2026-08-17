package auth

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestAccessTokenRoundTripIssAud(t *testing.T) {
	s := NewTokenService([]byte("access-secret-32-bytes-minimum!!"), []byte("refresh-secret-32-bytes-minimum!"), time.Minute, time.Hour).
		WithIssuerAudience("syntropy", "syntropy-api")
	uid := uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa")
	oid := uuid.MustParse("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb")
	tok, _, err := s.IssueAccess(uid, oid, RoleOwner, "a@b.c")
	if err != nil {
		t.Fatal(err)
	}
	c, err := s.ParseAccess(tok)
	if err != nil {
		t.Fatal(err)
	}
	if c.UserID != uid || c.OrgID != oid || c.Issuer != "syntropy" {
		t.Fatalf("%+v", c)
	}
	other := NewTokenService([]byte("access-secret-32-bytes-minimum!!"), []byte("refresh-secret-32-bytes-minimum!"), time.Minute, time.Hour).
		WithIssuerAudience("other", "syntropy-api")
	if _, err := other.ParseAccess(tok); err == nil {
		t.Fatal("wrong issuer must fail")
	}
}
