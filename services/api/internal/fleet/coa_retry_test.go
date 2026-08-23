package fleet

import "testing"

func TestShouldRetryCoA(t *testing.T) {
	if !ShouldRetryCoA("Disconnect-NAK") || !ShouldRetryCoA("COA_TIMEOUT") {
		t.Fatal("nak/timeout must retry")
	}
	if !ShouldRetryCoA("CoA-NAK") || !ShouldRetryCoA("COA_DIAL") {
		t.Fatal("coa nak/dial must retry")
	}
	if ShouldRetryCoA("Disconnect-ACK") {
		t.Fatal("ack must not retry")
	}
	if ShouldRetryCoA("HUB_DISABLED") || ShouldRetryCoA("COA_NO_SECRET") {
		t.Fatal("unrecoverable codes must not retry")
	}
}
