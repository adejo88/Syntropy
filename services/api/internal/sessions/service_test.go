package sessions

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestSessionCursorRoundTrip(t *testing.T) {
	want := cursor{ExpiresAt: time.Now().UTC().Truncate(time.Second), Entitlement: uuid.New(), Session: "acct-unique"}
	got, err := decodeCursor(encodeCursor(want))
	if err != nil {
		t.Fatal(err)
	}
	if !got.ExpiresAt.Equal(want.ExpiresAt) || got.Entitlement != want.Entitlement || got.Session != want.Session {
		t.Fatalf("cursor round trip = %+v, want %+v", got, want)
	}
}

func TestSessionCursorRejectsInvalidInput(t *testing.T) {
	if _, err := decodeCursor("not-a-cursor"); err == nil {
		t.Fatal("invalid cursor must be rejected")
	}
}

func TestFreshAfterDefaultAndOverride(t *testing.T) {
	s := NewService(nil)
	if s.freshSQL() != "make_interval(secs => 150)" {
		t.Fatalf("default fresh SQL %s", s.freshSQL())
	}
	s = s.WithFreshAfter(90 * time.Second)
	if s.freshSQL() != "make_interval(secs => 90)" {
		t.Fatalf("custom fresh SQL %s", s.freshSQL())
	}
}
