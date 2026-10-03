package agents

import (
	"testing"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/voucherhash"
)

// AAA-04 (D4): issuance must not fall back to the bare sha256 just because the
// hasher was forgotten in wiring — that is the digest this task exists to remove.
func TestHashCodeFailsWithoutHasher(t *testing.T) {
	s := NewService(nil, nil)
	if _, err := s.hashCode(uuid.New(), "ABC123XY"); err == nil {
		t.Fatal("expected an error when no code hasher is configured")
	}
}

func TestHashCodeIsOrgScoped(t *testing.T) {
	h, err := voucherhash.New(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(nil, nil).WithCodeHasher(h)
	a, err := s.hashCode(uuid.New(), "ABC123XY")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := s.hashCode(uuid.New(), "ABC123XY")
	if string(a) == string(b) {
		t.Fatal("two orgs must not share a digest for the same code")
	}
	if string(a) == string(voucherhash.LegacyHash("ABC123XY")) {
		t.Fatal("wrote the legacy digest")
	}
}
