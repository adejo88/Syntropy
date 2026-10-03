package outbox

import "testing"

func TestUpgradeNAKIsDone(t *testing.T) {
	if !upgradeNAKDone("CoA-NAK") {
		t.Fatal("upgrade CoA-NAK means the session died with the router")
	}
	if upgradeNAKDone("COA_DIAL") || upgradeNAKDone("COA_TIMEOUT") || upgradeNAKDone("Disconnect-NAK") {
		t.Fatal("dial, timeout, and disconnect NAK must keep retrying")
	}
}
