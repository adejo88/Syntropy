package paystack

import (
	"context"
	"os"
	"strings"
	"testing"
)

func TestCreatePlanDoesNotSendUpdateExisting(t *testing.T) {
	b, err := os.ReadFile("client.go")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "update_existing_subscription") {
		t.Fatal("paystack client mentions update_existing_subscription")
	}
	code, err := NewClient(true).CreatePlan(context.Background(), "", "Syntropy monthly", "monthly", 2_000_000)
	if err != nil {
		t.Fatal(err)
	}
	if code != "PLN_mock" {
		t.Fatalf("mock plan code %q", code)
	}
}
