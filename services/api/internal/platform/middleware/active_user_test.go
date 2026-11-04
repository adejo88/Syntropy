package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/auth"
)

func TestRequireActiveUser(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	run := func(active bool, err error, withClaims bool) int {
		h := RequireActiveUser(func(context.Context, uuid.UUID) (bool, error) { return active, err })(ok)
		req := httptest.NewRequest("GET", "/", nil)
		if withClaims {
			req = req.WithContext(auth.WithClaims(req.Context(), &auth.Claims{UserID: uuid.New(), Typ: "member"}))
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	if c := run(true, nil, true); c != 204 {
		t.Fatalf("active %d", c)
	}
	if c := run(false, nil, true); c != 401 {
		t.Fatalf("locked %d", c)
	}
	if c := run(true, errors.New("db"), true); c != 503 {
		t.Fatalf("db error %d", c)
	}
	if c := run(true, nil, false); c != 401 {
		t.Fatalf("no principal %d", c)
	}
}
