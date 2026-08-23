package agents

import (
	"testing"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/radiuswriter"
)

func TestRedeemHTTPStatus(t *testing.T) {
	if got := RedeemHTTPStatus(RedeemResult{}); got != "pending_fulfillment" {
		t.Fatalf("not ready: %s", got)
	}
	if got := RedeemHTTPStatus(RedeemResult{Ready: true}); got != "active" {
		t.Fatalf("ready: %s", got)
	}
}

func TestRedeemResponseIncludesRestoreToken(t *testing.T) {
	id := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	out := RedeemResponse(RedeemResult{
		EntitlementID: id,
		Username:      "e_abc",
		Password:      "Z629N-5KQUM",
		Ready:         true,
		RestoreToken:  "tok_once",
	})
	if out["restore_token"] != "tok_once" {
		t.Fatalf("restore_token %v", out["restore_token"])
	}
	if out["status"] != "active" || out["ready"] != true {
		t.Fatalf("status/ready %+v", out)
	}
	empty := RedeemResponse(RedeemResult{EntitlementID: id})
	if _, ok := empty["restore_token"]; ok {
		t.Fatal("omit restore_token when empty")
	}
}

func TestNormalizedRedeemMAC(t *testing.T) {
	if got := radiuswriter.NormalizeMAC("aa-bb-cc-dd-ee-ff"); got != "AA:BB:CC:DD:EE:FF" {
		t.Fatalf("got %s", got)
	}
	if radiuswriter.NormalizeMAC("not-a-mac") != "" {
		t.Fatal("invalid mac must be empty so we skip the bind")
	}
}
