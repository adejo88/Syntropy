package registration

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTurnstileVerify(t *testing.T) {
	reply := `{"success":true,"action":"register","hostname":"app.example.test"}`
	var gotSecret, gotIP string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		gotSecret, gotIP = r.PostForm.Get("secret"), r.PostForm.Get("remoteip")
		_, _ = w.Write([]byte(reply))
	}))
	defer srv.Close()
	ts := &Turnstile{Secret: "s3cret", Hostnames: []string{"app.example.test"}, Action: "register", Endpoint: srv.URL}
	ctx := context.Background()

	if !ts.Verify(ctx, "tok", "203.0.113.9") || gotSecret != "s3cret" || gotIP != "203.0.113.9" {
		t.Fatalf("valid token refused (%q %q)", gotSecret, gotIP)
	}
	if ts.Verify(ctx, "", "") {
		t.Fatal("empty token must fail")
	}
	reply = `{"success":true,"action":"login","hostname":"app.example.test"}`
	if ts.Verify(ctx, "tok", "") {
		t.Fatal("wrong action must fail")
	}
	reply = `{"success":true,"action":"register","hostname":"evil.test"}`
	if ts.Verify(ctx, "tok", "") {
		t.Fatal("wrong hostname must fail")
	}
	reply = `{"success":false,"error-codes":["timeout-or-duplicate"]}`
	if ts.Verify(ctx, "tok", "") {
		t.Fatal("failed check must fail")
	}
	reply = `not json`
	if ts.Verify(ctx, "tok", "") {
		t.Fatal("garbage must fail closed")
	}
	down := &Turnstile{Secret: "s", Endpoint: "http://127.0.0.1:1"}
	if down.Verify(ctx, "tok", "") {
		t.Fatal("network failure must fail closed")
	}
}
