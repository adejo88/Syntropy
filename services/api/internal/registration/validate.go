// Package registration is the public "Register your company" application
// flow. An application never creates a tenant by itself: the applicant
// confirms their email (when the deployment sends mail) and a platform
// superadmin approves it, which runs the console create-org + owner invite.
//
// The public routes mount only when SYNTROPY_ALLOW_REGISTRATION=1; that flag is
// separate from SYNTROPY_ALLOW_SIGNUP (instant self-serve tenants), which stays off.
package registration

import (
	"net/mail"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ConsentVersion identifies the privacy notice text the applicant agreed to.
// Bump it whenever the notice on /privacy changes.
const ConsentVersion = "registration-privacy-2026-11-17"

// NigeriaStates is the 36 states plus the FCT. The web form uses the same list.
var NigeriaStates = []string{
	"Abia", "Adamawa", "Akwa Ibom", "Anambra", "Bauchi", "Bayelsa", "Benue", "Borno",
	"Cross River", "Delta", "Ebonyi", "Edo", "Ekiti", "Enugu", "FCT - Abuja", "Gombe",
	"Imo", "Jigawa", "Kaduna", "Kano", "Katsina", "Kebbi", "Kogi", "Kwara", "Lagos",
	"Nasarawa", "Niger", "Ogun", "Ondo", "Osun", "Oyo", "Plateau", "Rivers", "Sokoto",
	"Taraba", "Yobe", "Zamfara",
}

// BusinessTypes are the accepted business_type values.
var BusinessTypes = []string{
	"hotel", "estate", "school", "office", "cafe_restaurant", "event_venue",
	"isp_reseller", "religious", "healthcare", "other",
}

// SiteBuckets and RouterBuckets are the expected-size answers.
var (
	SiteBuckets   = []string{"1", "2-5", "6-20", "21+"}
	RouterBuckets = []string{"1-2", "3-10", "11-50", "51+"}
	HeardFrom     = []string{"referral", "search", "social", "event", "existing_customer", "other"}
)

func oneOf(v string, set []string) bool {
	for _, s := range set {
		if v == s {
			return true
		}
	}
	return false
}

// Input is the POST /v1/public/registrations body.
type Input struct {
	CompanyName     string `json:"company_name"`
	ContactName     string `json:"contact_name"`
	Email           string `json:"email"`
	Phone           string `json:"phone"`
	State           string `json:"state"`
	City            string `json:"city"`
	BusinessType    string `json:"business_type"`
	ExpectedSites   string `json:"expected_sites"`
	ExpectedRouters string `json:"expected_routers"`
	HeardFrom       string `json:"heard_from"`
	Notes           string `json:"notes"`
	Consent         bool   `json:"consent"`
	MarketingOptIn  bool   `json:"marketing_opt_in"`
	// Website is the honeypot. People never see it; bots fill it in.
	Website        string `json:"website"`
	FormToken      string `json:"form_token"`
	TurnstileToken string `json:"turnstile_token"`
}

// Application is a validated, normalized Input.
type Application struct {
	CompanyName     string `json:"company_name"`
	ContactName     string `json:"contact_name"`
	Email           string `json:"email"`
	PhoneE164       string `json:"phone_e164"`
	State           string `json:"state"`
	City            string `json:"city"`
	BusinessType    string `json:"business_type"`
	ExpectedSites   string `json:"expected_sites"`
	ExpectedRouters string `json:"expected_routers"`
	HeardFrom       string `json:"heard_from"`
	Notes           string `json:"notes"`
	ConsentVersion  string `json:"consent_version"`
	MarketingOptIn  bool   `json:"marketing_opt_in"`
}

var (
	nonDigit = regexp.MustCompile(`[\s\-().]`)
	// National significant number of a Nigerian mobile line: 10 digits,
	// 70x/80x/81x/90x/91x (NCC National Numbering Plan).
	ngMobileNSN = regexp.MustCompile(`^[789][01][0-9]{8}$`)
	urlish      = regexp.MustCompile(`(?i)(https?://|www\.)`)
	spaces      = regexp.MustCompile(`\s+`)
)

// NormalizePhone accepts 0803 123 4567, 08031234567, +2348031234567 or
// 2348031234567 and returns +2348031234567, or "" when it is not a Nigerian
// mobile number.
func NormalizePhone(raw string) string {
	s := nonDigit.ReplaceAllString(strings.TrimSpace(raw), "")
	switch {
	case strings.HasPrefix(s, "+234"):
		s = s[4:]
	case strings.HasPrefix(s, "234") && len(s) == 13:
		s = s[3:]
	case strings.HasPrefix(s, "0") && len(s) == 11:
		s = s[1:]
	default:
		return ""
	}
	if !ngMobileNSN.MatchString(s) {
		return ""
	}
	return "+234" + s
}

// NormalizeEmail lower-cases and trims, and rejects anything that is not a
// bare address (no display names, no comments).
func NormalizeEmail(raw string) (string, bool) {
	e := strings.ToLower(strings.TrimSpace(raw))
	if e == "" || len(e) > 254 {
		return "", false
	}
	addr, err := mail.ParseAddress(e)
	if err != nil || addr.Address != e {
		return "", false
	}
	at := strings.LastIndexByte(e, '@')
	if at < 1 || !strings.Contains(e[at+1:], ".") {
		return "", false
	}
	return e, true
}

// cleanText trims, collapses whitespace and drops control characters.
func cleanText(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' {
			return -1
		}
		return r
	}, s)
	return strings.TrimSpace(s)
}

func cleanLine(s string) string {
	return spaces.ReplaceAllString(cleanText(strings.ReplaceAll(s, "\n", " ")), " ")
}

// Validate returns the normalized application and per-field messages. The
// messages describe the submitted value only; they never depend on stored data.
func Validate(in Input) (Application, map[string]string) {
	errs := map[string]string{}
	app := Application{
		CompanyName:     cleanLine(in.CompanyName),
		ContactName:     cleanLine(in.ContactName),
		State:           strings.TrimSpace(in.State),
		City:            cleanLine(in.City),
		BusinessType:    strings.TrimSpace(in.BusinessType),
		ExpectedSites:   strings.TrimSpace(in.ExpectedSites),
		ExpectedRouters: strings.TrimSpace(in.ExpectedRouters),
		HeardFrom:       strings.TrimSpace(in.HeardFrom),
		Notes:           cleanText(in.Notes),
		ConsentVersion:  ConsentVersion,
		MarketingOptIn:  in.MarketingOptIn,
	}
	if n := utf8.RuneCountInString(app.CompanyName); n < 2 || n > 120 {
		errs["company_name"] = "Enter your company name (2 to 120 characters)"
	} else if urlish.MatchString(app.CompanyName) {
		errs["company_name"] = "Enter the company name without a web address"
	}
	if n := utf8.RuneCountInString(app.ContactName); n < 2 || n > 100 {
		errs["contact_name"] = "Enter your full name"
	} else if urlish.MatchString(app.ContactName) {
		errs["contact_name"] = "Enter your name without a web address"
	}
	if e, ok := NormalizeEmail(in.Email); ok {
		app.Email = e
	} else {
		errs["email"] = "Enter an email address in the correct format, like name@company.com"
	}
	if p := NormalizePhone(in.Phone); p != "" {
		app.PhoneE164 = p
	} else {
		errs["phone"] = "Enter a Nigerian mobile number, like 0803 123 4567 or +234 803 123 4567"
	}
	if !oneOf(app.State, NigeriaStates) {
		errs["state"] = "Select your state"
	}
	if n := utf8.RuneCountInString(app.City); n < 2 || n > 80 {
		errs["city"] = "Enter your city or town"
	}
	if !oneOf(app.BusinessType, BusinessTypes) {
		errs["business_type"] = "Select the type of business"
	}
	if !oneOf(app.ExpectedSites, SiteBuckets) {
		errs["expected_sites"] = "Select how many sites you expect"
	}
	if !oneOf(app.ExpectedRouters, RouterBuckets) {
		errs["expected_routers"] = "Select how many routers you expect"
	}
	if app.HeardFrom != "" && !oneOf(app.HeardFrom, HeardFrom) {
		errs["heard_from"] = "Select an option from the list"
	}
	if utf8.RuneCountInString(app.Notes) > 1000 {
		errs["notes"] = "Notes must be 1000 characters or fewer"
	}
	if !in.Consent {
		errs["consent"] = "Confirm that you agree to the privacy notice to continue"
	}
	return app, errs
}
