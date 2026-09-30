package privacy

import "testing"

func TestSanitizePublicURL(t *testing.T) {
	ok, err := SanitizePublicURL("https://cdn.example.com/logo.png")
	if err != nil || ok == "" {
		t.Fatalf("https: %q %v", ok, err)
	}
	if _, err := SanitizePublicURL("javascript:alert(1)"); err == nil {
		t.Fatal("javascript must fail")
	}
	if _, err := SanitizePublicURL("data:text/html,hi"); err == nil {
		t.Fatal("data must fail")
	}
	if _, err := SanitizePublicURL("http://evil.example/x"); err == nil {
		t.Fatal("public http must fail")
	}
	got, err := SanitizePublicURL("http://localhost:3000/logo.png")
	if err != nil || got == "" {
		t.Fatalf("localhost http: %v", err)
	}
	bare, err := SanitizePublicURL("facebook.com/mycafewifi")
	if err != nil || bare != "https://facebook.com/mycafewifi" {
		t.Fatalf("bare domain: got %q, err: %v", bare, err)
	}
	if s, err := SanitizePublicURL("  "); err != nil || s != "" {
		t.Fatal("empty")
	}
}
