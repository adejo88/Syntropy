package onboard

import "testing"

func TestSplitHostPort(t *testing.T) {
	h, p := splitHostPort("edge.example.com:51820", "localhost", 51820)
	if h != "edge.example.com" || p != 51820 {
		t.Fatalf("got %s %d", h, p)
	}
	h, p = splitHostPort("", "fallback", 99)
	if h != "fallback" || p != 99 {
		t.Fatalf("fallback got %s %d", h, p)
	}
}

func TestCompleteTokenHashRoundTrip(t *testing.T) {
	raw, hash, err := newCompleteToken()
	if err != nil || raw == "" || len(hash) != 32 {
		t.Fatalf("token: %v %s %d", err, raw, len(hash))
	}
	if string(hashCompleteToken(raw)) != string(hash) {
		t.Fatal("hash mismatch")
	}
	if string(hashCompleteToken(raw+"x")) == string(hash) {
		t.Fatal("different input must not match")
	}
}

func TestDefaultStepsDBOnly(t *testing.T) {
	s := defaultSteps()
	for _, step := range s {
		if step.ID == "edge_docker" || step.ID == "wireguard_host" {
			t.Fatalf("org create must not include infrastructure step %q", step.ID)
		}
	}
	if s[0].ID != "org" || s[len(s)-1].ID != "ready" {
		t.Fatal("unexpected step order")
	}
}
