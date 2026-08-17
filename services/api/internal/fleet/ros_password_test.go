package fleet

import (
	"crypto/rand"
	"testing"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/kms"
)

func TestOpenROSPasswordPrefersEnvelope(t *testing.T) {
	master := make([]byte, 32)
	if _, err := rand.Read(master); err != nil {
		t.Fatal(err)
	}
	p, err := kms.NewLocalProvider(master, "local/test", 1)
	if err != nil {
		t.Fatal(err)
	}
	s := &Service{kms: p}
	org := uuid.MustParse("66666666-6666-6666-6666-666666666666")
	env, err := p.Encrypt([]byte("ros-secret"), kms.AAD(org, kms.PurposeROSAPI))
	if err != nil {
		t.Fatal(err)
	}
	got := s.openROSPassword(org, "stale-plaintext", env.Ciphertext, env.DEKWrapped, env.KeyID, env.KeyVersion)
	if got != "ros-secret" {
		t.Fatalf("got %q", got)
	}
}

func TestOpenROSPasswordPlaintextFallback(t *testing.T) {
	s := &Service{}
	org := uuid.MustParse("77777777-7777-7777-7777-777777777777")
	got := s.openROSPassword(org, "legacy-plain", nil, nil, "", 0)
	if got != "legacy-plain" {
		t.Fatalf("got %q", got)
	}
}
