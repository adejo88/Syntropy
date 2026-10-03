package grace

import "testing"

func TestApplyPolicyDefaults(t *testing.T) {
	p := applyPolicyDefaults(policy{})
	if p.Enabled {
		t.Fatal("grace must default off")
	}
	if p.MaxDurationSec != 300 {
		t.Fatal(p.MaxDurationSec)
	}
	if p.GraceRateLimit != "256k/256k" {
		t.Fatalf("grace rate: %s", p.GraceRateLimit)
	}
}

func TestGraceIdentityOK(t *testing.T) {
	if GraceIdentityOK("", "") {
		t.Fatal("empty identity must fail")
	}
	if !GraceIdentityOK("aa:bb:cc:dd:ee:ff", "") {
		t.Fatal("mac only ok")
	}
	if !GraceIdentityOK("", "10.10.0.5") {
		t.Fatal("ip only ok")
	}
}

func TestNormalizeGraceMAC(t *testing.T) {
	if mac, err := NormalizeGraceMAC(""); err != nil || mac != "" {
		t.Fatalf("empty: %q %v", mac, err)
	}
	mac, err := NormalizeGraceMAC("aa-bb-cc-dd-ee-ff")
	if err != nil || mac != "AA:BB:CC:DD:EE:FF" {
		t.Fatalf("mac: %q %v", mac, err)
	}
	if _, err := NormalizeGraceMAC("not-a-mac"); err != ErrInvalidInput {
		t.Fatalf("garbage mac: %v", err)
	}
}
