package authula

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestRequestContextDropsParentChiRoute(t *testing.T) {
	parent := chi.NewRouter()
	parent.Post("/v1/auth/login", func(w http.ResponseWriter, r *http.Request) {
		child := chi.NewRouter()
		child.Post("/authula/email-password/sign-up", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusCreated)
		})
		req := httptest.NewRequest(http.MethodPost, "/authula/email-password/sign-up", nil).WithContext(requestContext(r.Context()))
		rec := httptest.NewRecorder()
		child.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("nested status %d", rec.Code)
		}
	})
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/login", nil)
	parent.ServeHTTP(httptest.NewRecorder(), req)
}
