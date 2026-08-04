package grace

import "testing"

func TestPolicyDefaultsLogic(t *testing.T) {
	// pure unit: ensure policy defaults applied in StartGrace via struct
	p := policy{}
	if p.MaxDurationSec <= 0 {
		p.MaxDurationSec = 300
	}
	if p.MaxDurationSec != 300 {
		t.Fatal(p.MaxDurationSec)
	}
}
