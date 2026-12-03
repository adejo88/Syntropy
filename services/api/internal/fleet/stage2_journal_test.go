package fleet

import "testing"

func TestStage2SpecHashRedactsSecretsAndIsDeterministic(t *testing.T) {
	spec := Stage2Spec{WANInterface: "ether1", WANPPPoEPass: "secret-one", PortalSlug: "demo"}
	a := stage2SpecHash(spec)
	if a != stage2SpecHash(spec) {
		t.Fatal("hash must be deterministic")
	}
	spec.WANPPPoEPass = "secret-two"
	if a != stage2SpecHash(spec) {
		t.Fatal("hash must not change when only the redacted password changes")
	}
	spec.PortalSlug = "other"
	if a == stage2SpecHash(spec) {
		t.Fatal("hash must change with desired-state content")
	}
}

func TestStage2FailurePolicy(t *testing.T) {
	if got := stage2FailurePolicy("hotspot", "dial tcp: i/o timeout"); got != "retry" {
		t.Fatalf("transient failure policy=%q", got)
	}
	if got := stage2FailurePolicy("wan", "permission denied"); got != "manual" {
		t.Fatalf("WAN failure policy=%q", got)
	}
	if got := stage2FailurePolicy("verification", "portal verification failed"); got != "hold" {
		t.Fatalf("verification failure policy=%q", got)
	}
}

func TestStage2TransientErrorClassification(t *testing.T) {
	for _, tc := range []struct {
		msg       string
		class     string
		transient bool
	}{
		{"dial tcp 10.0.0.3:8728: i/o timeout", "offline", true},
		{"router rebooted during apply", "rebooted", true},
		{"not enough permissions (9)", "permission", false},
		{"portal slug is required", "invalid_spec", false},
		{"ros login failed: invalid user name or password (6)", "credentials", false},
	} {
		if got := stage2ErrorClass(tc.msg); got != tc.class {
			t.Errorf("%q: class=%q want %q", tc.msg, got, tc.class)
		}
		if got := IsTransientStage2Error(tc.msg); got != tc.transient {
			t.Errorf("%q: transient=%v want %v", tc.msg, got, tc.transient)
		}
	}
}
