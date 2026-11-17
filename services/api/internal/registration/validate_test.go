package registration

import (
	"strings"
	"testing"
)

func TestNormalizePhone(t *testing.T) {
	ok := map[string]string{
		"08031234567":       "+2348031234567",
		"0803 123 4567":     "+2348031234567",
		"+234 803 123 4567": "+2348031234567",
		"2348031234567":     "+2348031234567",
		"(0913) 123-4567":   "+2349131234567",
		"+234-701-000-0000": "+2347010000000",
		"0815.123.4567":     "+2348151234567",
		" +2349051234567 ":  "+2349051234567",
		"+2348101234567":    "+2348101234567",
		"07061234567":       "+2347061234567",
	}
	for in, want := range ok {
		if got := NormalizePhone(in); got != want {
			t.Errorf("NormalizePhone(%q) = %q, want %q", in, got, want)
		}
	}
	bad := []string{"", "0803123456", "080312345678", "+44 7911 123456", "+2346031234567",
		"08231234567", "0703abc4567", "+234 803 123 45678", "8031234567", "+2340803123456"}
	for _, in := range bad {
		if got := NormalizePhone(in); got != "" {
			t.Errorf("NormalizePhone(%q) = %q, want empty", in, got)
		}
	}
}

func TestNormalizeEmail(t *testing.T) {
	if e, ok := NormalizeEmail("  Ada@Example.COM "); !ok || e != "ada@example.com" {
		t.Fatalf("got %q %v", e, ok)
	}
	for _, in := range []string{"", "ada", "ada@", "Ada <ada@example.com>", "ada@localhost", "a b@example.com"} {
		if _, ok := NormalizeEmail(in); ok {
			t.Errorf("%q accepted", in)
		}
	}
}

func validInput() Input {
	return Input{
		CompanyName: "  Lekki   Hotspots Ltd ", ContactName: "Ada Obi", Email: "Ada@Lekki.ng",
		Phone: "0803 123 4567", State: "Lagos", City: "Lekki", BusinessType: "hotel",
		ExpectedSites: "2-5", ExpectedRouters: "3-10", HeardFrom: "referral",
		Notes: "Two branches", Consent: true,
	}
}

func TestValidateNormalizes(t *testing.T) {
	app, errs := Validate(validInput())
	if len(errs) != 0 {
		t.Fatalf("errors: %v", errs)
	}
	if app.CompanyName != "Lekki Hotspots Ltd" || app.Email != "ada@lekki.ng" || app.PhoneE164 != "+2348031234567" {
		t.Fatalf("normalized: %+v", app)
	}
	if app.ConsentVersion != ConsentVersion {
		t.Fatal("consent version must be the server constant")
	}
}

func TestValidateFieldErrors(t *testing.T) {
	in := validInput()
	in.CompanyName = "x"
	in.ContactName = "Visit https://spam.example"
	in.Email = "nope"
	in.Phone = "12345"
	in.State = "Atlantis"
	in.City = ""
	in.BusinessType = "casino"
	in.ExpectedSites = "1000"
	in.ExpectedRouters = ""
	in.HeardFrom = "tv"
	in.Consent = false
	_, errs := Validate(in)
	for _, f := range []string{"company_name", "contact_name", "email", "phone", "state", "city",
		"business_type", "expected_sites", "expected_routers", "heard_from", "consent"} {
		if errs[f] == "" {
			t.Errorf("missing error for %s", f)
		}
	}
	in = validInput()
	in.CompanyName = "Cheap pills www.spam.test"
	if _, errs := Validate(in); errs["company_name"] == "" {
		t.Error("company name with a web address must be refused")
	}
	in = validInput()
	in.Notes = strings.Repeat("a", 1001)
	if _, errs := Validate(in); errs["notes"] == "" {
		t.Error("notes over 1000 characters must be refused")
	}
}

func TestValidateStripsControlCharacters(t *testing.T) {
	in := validInput()
	in.CompanyName = "Acme\x00\r\nWiFi"
	app, errs := Validate(in)
	if len(errs) != 0 || app.CompanyName != "Acme WiFi" {
		t.Fatalf("%q %v", app.CompanyName, errs)
	}
}

func TestStatesListComplete(t *testing.T) {
	if len(NigeriaStates) != 37 {
		t.Fatalf("36 states + FCT, got %d", len(NigeriaStates))
	}
}
