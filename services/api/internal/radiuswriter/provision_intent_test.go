package radiuswriter

import "testing"

func TestProvisionClosesIntentSkipsGrace(t *testing.T) {
	if provisionClosesIntent("grace") {
		t.Fatal("grace provisioning must leave the checkout open for the later payment")
	}
	for _, source := range []string{"payment", "", "auto_renew"} {
		if !provisionClosesIntent(source) {
			t.Fatalf("%q must close the payment intent", source)
		}
	}
}
