package authn

import "testing"

func TestTokenForbidden(t *testing.T) {
	if TokenForbidden(DefaultLabToken, false) != true {
		t.Fatal("default lab token must be forbidden outside lab")
	}
	if TokenForbidden("", false) != true {
		t.Fatal("empty token must be forbidden outside lab")
	}
	if TokenForbidden("change-me-hub-agent-token", false) != true {
		t.Fatal("change-me token must be forbidden")
	}
	if TokenForbidden("CHANGE_ME_LONG_RANDOM", false) != true {
		t.Fatal("CHANGE_ME token must be forbidden")
	}
	if TokenForbidden(DefaultLabToken, true) {
		t.Fatal("lab may use the example token")
	}
	if TokenForbidden("a-long-random-hub-token-not-an-example-xx", false) {
		t.Fatal("non-placeholder token must be allowed")
	}
}

func TestInsecureLabForbidden(t *testing.T) {
	if InsecureLabForbidden(false, "production") {
		t.Fatal("lab mode off is always allowed")
	}
	if !InsecureLabForbidden(true, "production") {
		t.Fatal("INSECURE_LAB must not run as production")
	}
	if !InsecureLabForbidden(true, "") {
		t.Fatal("INSECURE_LAB requires explicit SYNTROPY_ENV=lab")
	}
	if InsecureLabForbidden(true, "lab") {
		t.Fatal("explicit lab env may use INSECURE_LAB")
	}
}

func TestTokenMatch(t *testing.T) {
	if TokenMatch("abc", "") {
		t.Fatal("empty want must not match")
	}
	if !TokenMatch("secret", "secret") {
		t.Fatal("equal tokens")
	}
	if TokenMatch("secret", "Secret") {
		t.Fatal("compare is exact")
	}
}
