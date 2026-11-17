package registration

import (
	"testing"
	"time"
)

func TestFormToken(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	f := NewFormSigner([]byte("secret-secret-secret-secret-1234"))
	f.now = func() time.Time { return now }
	tok := f.Issue()

	if err := f.Check(tok); err != ErrFormTooFast {
		t.Fatalf("immediate submit: %v", err)
	}
	now = now.Add(MinFillTime)
	if err := f.Check(tok); err != nil {
		t.Fatalf("after min fill time: %v", err)
	}
	now = now.Add(MaxFormAge)
	if err := f.Check(tok); err != ErrFormToken {
		t.Fatalf("stale token: %v", err)
	}

	now = time.Unix(1_800_000_000, 0)
	tok = f.Issue()
	now = now.Add(10 * time.Second)
	other := NewFormSigner([]byte("another-secret-another-secret-12"))
	other.now = f.now
	if err := other.Check(tok); err != ErrFormToken {
		t.Fatalf("token from another key: %v", err)
	}
	for _, bad := range []string{"", "abc", "abc.def", tok + "x", "." + tok} {
		if err := f.Check(bad); err != ErrFormToken {
			t.Errorf("Check(%q) = %v", bad, err)
		}
	}
	if f.Issue() == f.Issue() {
		t.Fatal("tokens carry a random nonce")
	}
}
