package fleet

import "testing"

func TestEdgePolicyProven(t *testing.T) {
	const canonical = "group=read|write|api|test|reboot|password|sensitive|policy|ftp; api_disabled=false"
	if !edgePolicyProven(canonical) {
		t.Fatal("canonical probe note must prove the edge policy")
	}
	// The note the hub used to emit. It is not evidence of test or reboot.
	if edgePolicyProven("group=read|write|api|password|sensitive|policy; api_disabled=false") {
		t.Fatal("note without test and reboot must not prove the policy")
	}
	if edgePolicyProven("group=read|write|api|test|reboot|password|sensitive") {
		t.Fatal("note without the policy bit must not prove the policy")
	}
}
