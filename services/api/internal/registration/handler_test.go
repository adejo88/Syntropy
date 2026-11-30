package registration

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/salanium/syntropy/services/api/internal/ratelimit"
)

type fakeStore struct {
	outcome  string
	submits  int
	last     Application
	verifyOK bool
}

func (f *fakeStore) Submit(_ context.Context, app Application, _ []byte) (string, error) {
	f.submits++
	f.last = app
	return f.outcome, nil
}

func (f *fakeStore) Verify(_ context.Context, raw string) error {
	if f.verifyOK && raw == "good" {
		return nil
	}
	return ErrInvalidToken
}

type fakeHuman struct{ ok bool }

func (f fakeHuman) Verify(context.Context, string, string) bool { return f.ok }

func freshLimits(t *testing.T) {
	t.Helper()
	saved := []*ratelimit.Limiter{submitIP, submitIPDay, submitEmail, submitGlobal, verifyIP, configIP}
	submitIP, submitIPDay, submitEmail = ratelimit.New(1000, time.Hour), ratelimit.New(1000, time.Hour), ratelimit.New(1000, time.Hour)
	submitGlobal, verifyIP, configIP = ratelimit.New(1000, time.Hour), ratelimit.New(1000, time.Hour), ratelimit.New(1000, time.Hour)
	t.Cleanup(func() {
		submitIP, submitIPDay, submitEmail, submitGlobal, verifyIP, configIP = saved[0], saved[1], saved[2], saved[3], saved[4], saved[5]
	})
}

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func newTestHandler(store Store, email bool, opts Options) (*Handler, *clock) {
	c := &clock{t: time.Unix(1_800_000_000, 0)}
	opts.Now = c.now
	return NewHandler(store, email, []byte("0123456789abcdef0123456789abcdef"), opts), c
}

func formToken(t *testing.T, h *Handler) string {
	t.Helper()
	rec := httptest.NewRecorder()
	h.Config(rec, httptest.NewRequest(http.MethodGet, "/v1/public/registrations/config", nil))
	var cfg struct {
		FormToken string `json:"form_token"`
		States    any    `json:"options"`
	}
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &cfg) != nil || cfg.FormToken == "" {
		t.Fatalf("config %d %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("config must not be cached")
	}
	return cfg.FormToken
}

func body(token string, mut func(m map[string]any)) string {
	m := map[string]any{
		"company_name": "Lekki Hotspots", "contact_name": "Ada Obi", "email": "ada@lekki.ng",
		"phone": "08031234567", "state": "Lagos", "city": "Lekki", "business_type": "hotel",
		"expected_sites": "1", "expected_routers": "1-2", "consent": true, "form_token": token,
	}
	if mut != nil {
		mut(m)
	}
	b, _ := json.Marshal(m)
	return string(b)
}

func submit(h *Handler, b string, ip string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/v1/public/registrations", strings.NewReader(b))
	req.RemoteAddr = ip + ":5555"
	rec := httptest.NewRecorder()
	h.Submit(rec, req)
	return rec
}

func TestSubmitHappyPathAndEnumerationSafety(t *testing.T) {
	freshLimits(t)
	store := &fakeStore{outcome: "created"}
	h, c := newTestHandler(store, true, Options{})
	tok := formToken(t, h)
	c.t = c.t.Add(5 * time.Second)

	first := submit(h, body(tok, nil), "198.51.100.1")
	if first.Code != http.StatusAccepted || store.submits != 1 || store.last.PhoneE164 != "+2348031234567" {
		t.Fatalf("submit %d %s %+v", first.Code, first.Body.String(), store.last)
	}
	if !strings.Contains(first.Body.String(), `"next":"verify_email"`) {
		t.Fatalf("next step: %s", first.Body.String())
	}
	// An address that already has an account, or an open application, gets
	// the identical status and body.
	for _, outcome := range []string{"account_exists", "already_queued", "resent", "throttled"} {
		store.outcome = outcome
		rec := submit(h, body(tok, nil), "198.51.100.1")
		if rec.Code != first.Code || rec.Body.String() != first.Body.String() {
			t.Fatalf("%s leaked: %d %s", outcome, rec.Code, rec.Body.String())
		}
	}
}

func TestSubmitEmailOffSaysReview(t *testing.T) {
	freshLimits(t)
	store := &fakeStore{outcome: "created"}
	h, c := newTestHandler(store, false, Options{})
	tok := formToken(t, h)
	c.t = c.t.Add(5 * time.Second)
	rec := submit(h, body(tok, nil), "198.51.100.2")
	if rec.Code != 202 || !strings.Contains(rec.Body.String(), `"next":"review"`) {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
}

func TestHoneypotAndTimeTrapLookLikeSuccess(t *testing.T) {
	freshLimits(t)
	store := &fakeStore{outcome: "created"}
	h, c := newTestHandler(store, true, Options{})
	tok := formToken(t, h)
	c.t = c.t.Add(5 * time.Second)
	ok := submit(h, body(tok, nil), "198.51.100.3")
	store.submits = 0

	trap := submit(h, body(tok, func(m map[string]any) { m["website"] = "http://spam.test" }), "198.51.100.3")
	if trap.Code != ok.Code || trap.Body.String() != ok.Body.String() || store.submits != 0 {
		t.Fatalf("honeypot: %d %s stored=%d", trap.Code, trap.Body.String(), store.submits)
	}
	fresh := formToken(t, h) // issued "now": submitted instantly
	fast := submit(h, body(fresh, nil), "198.51.100.3")
	if fast.Code != ok.Code || fast.Body.String() != ok.Body.String() || store.submits != 0 {
		t.Fatalf("time trap: %d %s stored=%d", fast.Code, fast.Body.String(), store.submits)
	}
	if rec := submit(h, body("forged.token", nil), "198.51.100.3"); rec.Code != 400 || !strings.Contains(rec.Body.String(), "REGISTRATION_FORM_EXPIRED") {
		t.Fatalf("forged token: %d %s", rec.Code, rec.Body.String())
	}
	if store.submits != 0 {
		t.Fatal("nothing may be stored")
	}
}

func TestSubmitValidationErrors(t *testing.T) {
	freshLimits(t)
	store := &fakeStore{outcome: "created"}
	h, c := newTestHandler(store, true, Options{})
	tok := formToken(t, h)
	c.t = c.t.Add(5 * time.Second)
	rec := submit(h, body(tok, func(m map[string]any) {
		m["phone"] = "+44 7911 123456"
		m["consent"] = false
	}), "198.51.100.4")
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `"phone"`) ||
		!strings.Contains(rec.Body.String(), `"consent"`) || store.submits != 0 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if rec := submit(h, `{"company_name":"x","unknown":1}`, "198.51.100.4"); rec.Code != 400 {
		t.Fatalf("unknown field %d", rec.Code)
	}
	big := body(tok, func(m map[string]any) { m["notes"] = strings.Repeat("a", MaxBodyBytes) })
	if rec := submit(h, big, "198.51.100.4"); rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized body %d", rec.Code)
	}
}

func TestSubmitRateLimits(t *testing.T) {
	freshLimits(t)
	submitIP = ratelimit.New(2, time.Hour)
	submitEmail = ratelimit.New(1, time.Hour)
	store := &fakeStore{outcome: "created"}
	h, c := newTestHandler(store, true, Options{})
	tok := formToken(t, h)
	c.t = c.t.Add(5 * time.Second)

	a := submit(h, body(tok, nil), "198.51.100.5")
	b := submit(h, body(tok, nil), "198.51.100.5") // same email: silently dropped
	if a.Code != 202 || b.Code != 202 || b.Body.String() != a.Body.String() || store.submits != 1 {
		t.Fatalf("email budget: %d %d submits=%d", a.Code, b.Code, store.submits)
	}
	third := submit(h, body(tok, nil), "198.51.100.5")
	if third.Code != http.StatusTooManyRequests || third.Header().Get("Retry-After") == "" {
		t.Fatalf("ip budget: %d", third.Code)
	}
	// Another address is unaffected.
	other := submit(h, body(tok, func(m map[string]any) { m["email"] = "bola@example.ng" }), "198.51.100.6")
	if other.Code != 202 || store.submits != 2 {
		t.Fatalf("other ip %d submits=%d", other.Code, store.submits)
	}
}

func TestSubmitHumanCheck(t *testing.T) {
	freshLimits(t)
	store := &fakeStore{outcome: "created"}
	h, c := newTestHandler(store, true, Options{Human: fakeHuman{ok: false}, TurnstileSiteKey: "site"})
	tok := formToken(t, h)
	c.t = c.t.Add(5 * time.Second)
	if rec := submit(h, body(tok, nil), "198.51.100.7"); rec.Code != 400 || store.submits != 0 {
		t.Fatalf("failed challenge %d", rec.Code)
	}
	h.opts.Human = fakeHuman{ok: true}
	if rec := submit(h, body(tok, func(m map[string]any) { m["turnstile_token"] = "x" }), "198.51.100.7"); rec.Code != 202 || store.submits != 1 {
		t.Fatalf("passed challenge %d", rec.Code)
	}
}

func TestVerifyGenericFailure(t *testing.T) {
	freshLimits(t)
	h, _ := newTestHandler(&fakeStore{verifyOK: true}, true, Options{})
	post := func(b string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.Verify(rec, httptest.NewRequest(http.MethodPost, "/v1/public/registrations/verify", strings.NewReader(b)))
		return rec
	}
	if rec := post(`{"token":"good"}`); rec.Code != 200 {
		t.Fatalf("good %d", rec.Code)
	}
	bad, empty := post(`{"token":"bad"}`), post(`{"token":""}`)
	if bad.Code != 400 || empty.Code != 400 || bad.Body.String() != empty.Body.String() {
		t.Fatalf("bad %d %s / %d %s", bad.Code, bad.Body.String(), empty.Code, empty.Body.String())
	}
	verifyIP = ratelimit.New(1, time.Hour)
	_ = post(`{"token":"bad"}`)
	if rec := post(`{"token":"bad"}`); rec.Code != 429 {
		t.Fatalf("verify throttle %d", rec.Code)
	}
}

func TestEmailsCarryNoApplicantTextBeforeVerification(t *testing.T) {
	_, verify := VerifyEmail("https://app.example.test/register/verify?t=abc", time.Now())
	_, exists := AccountExistsEmail("https://app.example.test/login")
	for _, b := range []string{verify, exists} {
		if strings.Contains(b, "Lekki") {
			t.Fatal("template must not echo applicant input")
		}
	}
	subj, _ := RejectedEmail("Acme\r\nBcc: x@y", "")
	if strings.ContainsAny(subj, "\r\n") {
		t.Fatalf("subject not sanitized: %q", subj)
	}
}
