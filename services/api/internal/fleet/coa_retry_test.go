package fleet

import (
	"testing"
	"time"
)

func TestCoAHTTPTimeoutOutlastsHubUDP(t *testing.T) {
	// services/hub-agent/internal/coa: DialTimeout 3s + ReadWait 4s.
	const hubBudget = 3*time.Second + 4*time.Second
	if CoAHTTPTimeout <= hubBudget {
		t.Fatalf("CoAHTTPTimeout %s must exceed hub UDP budget %s so a silent NAS returns COA_TIMEOUT", CoAHTTPTimeout, hubBudget)
	}
}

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
