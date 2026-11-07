package push

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/platform/middleware"
)

type memStore struct {
	device Device
	calls  int
}

func (m *memStore) Upsert(ctx context.Context, orgID, userID uuid.UUID, platform, token, version string) (Device, error) {
	m.calls++
	if m.device.ID == uuid.Nil {
		m.device.ID = uuid.New()
	}
	m.device.Platform = platform
	m.device.AppVersion = version
	return m.device, nil
}

func (m *memStore) Delete(ctx context.Context, userID, id uuid.UUID) error {
	if id != m.device.ID {
		return ErrNotFound
	}
	return nil
}

func TestRegisterIdempotentAndViewerAllowed(t *testing.T) {
	store := &memStore{}
	h := NewHandler(store)
	body := `{"platform":"android","push_token":"tok","app_version":"1.0.0"}`
	var first string
	for i := 0; i < 2; i++ {
		req := httptest.NewRequest(http.MethodPost, "/v1/me/devices", strings.NewReader(body))
		req = req.WithContext(middleware.WithPrincipal(req.Context(), &auth.Claims{
			UserID: uuid.New(), OrgID: uuid.New(), Role: auth.RoleViewer,
		}))
		rec := httptest.NewRecorder()
		h.Register(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
		}
		if i == 0 {
			first = rec.Body.String()
		} else if rec.Body.String() != first {
			t.Fatalf("second response changed: %s vs %s", first, rec.Body.String())
		}
	}
	if store.calls != 2 {
		t.Fatalf("calls %d", store.calls)
	}
}

func TestCashierRegistersAndDeletesOwnDevice(t *testing.T) {
	id := uuid.New()
	user := uuid.New()
	store := &memStore{device: Device{ID: id}}
	h := NewHandler(store)
	req := httptest.NewRequest(http.MethodPost, "/v1/me/devices", strings.NewReader(`{"platform":"ios","push_token":"tok","app_version":"1.0.0"}`))
	req = req.WithContext(middleware.WithPrincipal(req.Context(), &auth.Claims{
		UserID: user, OrgID: uuid.New(), Role: auth.RoleCashier,
	}))
	rec := httptest.NewRecorder()
	h.Register(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("register %d %s", rec.Code, rec.Body.String())
	}
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", id.String())
	del := httptest.NewRequest(http.MethodDelete, "/v1/me/devices/"+id.String(), nil)
	del = del.WithContext(context.WithValue(middleware.WithPrincipal(del.Context(), &auth.Claims{
		UserID: user, OrgID: uuid.New(), Role: auth.RoleCashier,
	}), chi.RouteCtxKey, rctx))
	rec = httptest.NewRecorder()
	h.Delete(rec, del)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete %d", rec.Code)
	}
}

func TestPushRejectsUnknownRole(t *testing.T) {
	h := NewHandler(&memStore{})
	req := httptest.NewRequest(http.MethodPost, "/v1/me/devices", strings.NewReader(`{"platform":"ios","push_token":"tok","app_version":"1.0.0"}`))
	req = req.WithContext(middleware.WithPrincipal(req.Context(), &auth.Claims{
		UserID: uuid.New(), OrgID: uuid.New(), Role: "agent",
	}))
	rec := httptest.NewRecorder()
	h.Register(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("register %d", rec.Code)
	}
	del := httptest.NewRequest(http.MethodDelete, "/v1/me/devices/"+uuid.NewString(), nil)
	del = del.WithContext(middleware.WithPrincipal(del.Context(), &auth.Claims{
		UserID: uuid.New(), OrgID: uuid.New(), Role: "agent",
	}))
	rec = httptest.NewRecorder()
	h.Delete(rec, del)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("delete %d", rec.Code)
	}
}

func TestDeleteOtherMemberIsNotFound(t *testing.T) {
	id := uuid.New()
	store := &memStore{device: Device{ID: id}}
	h := NewHandler(store)
	req := httptest.NewRequest(http.MethodDelete, "/v1/me/devices/"+uuid.NewString(), nil)
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", uuid.NewString())
	req = req.WithContext(context.WithValue(middleware.WithPrincipal(req.Context(), &auth.Claims{
		UserID: uuid.New(), OrgID: uuid.New(), Role: auth.RoleOwner,
	}), chi.RouteCtxKey, rctx))
	rec := httptest.NewRecorder()
	h.Delete(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status %d", rec.Code)
	}
}
