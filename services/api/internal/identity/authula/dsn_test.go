package authula

import (
	"strings"
	"testing"
)

func TestGuardDSN(t *testing.T) {
	const (
		app = "postgres://syntropy:secret-app@127.0.0.1:5432/phase_e_app_test?sslmode=disable"
		ok  = "postgres://authula:secret-auth@127.0.0.1:54331/phase_e_auth_proof?sslmode=disable&options=-csearch_path%3Dauthula"
	)
	if err := GuardDSN(ok, app); err != nil {
		t.Fatal(err)
	}
	spaced := "postgres://authula:secret-auth@127.0.0.1:54331/phase_e_auth_proof?sslmode=disable&options=-c%20search_path%3Dauthula"
	if err := GuardDSN(spaced, app); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		raw  string
		app  string
		want string
	}{
		{name: "empty", want: "empty"},
		{name: "lab port", raw: "postgres://authula:secret-auth@127.0.0.1:5433/phase_e_auth_proof?options=-csearch_path%3Dauthula", app: app, want: "lab postgres port"},
		{name: "app name", raw: "postgres://authula:secret-auth@127.0.0.1:54331/syntropy?options=-csearch_path%3Dauthula", app: app, want: "refused database"},
		{name: "postgres name", raw: "postgres://authula:secret-auth@127.0.0.1:54331/postgres?options=-csearch_path%3Dauthula", app: app, want: "refused database"},
		{name: "identity test name", raw: "postgres://authula:secret-auth@127.0.0.1:54331/syntropy_identity_test?options=-csearch_path%3Dauthula", app: app, want: "refused database"},
		{name: "missing search path", raw: "postgres://authula:secret-auth@127.0.0.1:54331/phase_e_auth_proof", app: app, want: "missing search_path"},
		{name: "public", raw: "postgres://authula:secret-auth@127.0.0.1:54331/phase_e_auth_proof?options=-csearch_path%3Dpublic", app: app, want: "includes public"},
		{name: "two paths", raw: "postgres://authula:secret-auth@127.0.0.1:54331/phase_e_auth_proof?options=-csearch_path%3Dauthula%20-csearch_path%3Dauthula", app: app, want: "more than one search_path"},
		{name: "same database", raw: "postgres://authula:secret-auth@127.0.0.1:5432/phase_e_app_test?options=-csearch_path%3Dauthula", app: app, want: "application database"},
		{name: "missing app", raw: ok, app: "not a url", want: "application database url is missing"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := GuardDSN(tc.raw, tc.app)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err %v", err)
			}
			if strings.Contains(err.Error(), "secret-auth") || strings.Contains(err.Error(), "postgres://") {
				t.Fatal("dsn error contained a url or a password")
			}
		})
	}
}
