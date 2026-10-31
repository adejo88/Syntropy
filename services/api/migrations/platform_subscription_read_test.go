package migrations

import (
	"os"
	"strings"
	"testing"
)

func TestPlatformSubscriptionReadOmitsSecrets(t *testing.T) {
	up, err := os.ReadFile("000062_platform_subscription_read.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	text := string(up)
	for _, bad := range []string{
		"paystack_customer_code",
		"paystack_subscription_code",
		"paystack_plan_code",
		"finance_journals",
		"DecryptPaystackSecret",
		"voucher",
		"radius_secret",
	} {
		if strings.Contains(text, bad) {
			t.Fatalf("read migration contains %s", bad)
		}
	}
	if !strings.Contains(text, "syntropy.platform_admin") {
		t.Fatal("read functions do not check the platform GUC")
	}
}
