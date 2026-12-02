package portal

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/restore"
)

type fakeRestorer struct{ ent uuid.UUID }

func (f fakeRestorer) Redeem(context.Context, string, string) (uuid.UUID, error) { return f.ent, nil }
func (f fakeRestorer) LoadSession(context.Context, uuid.UUID) (restore.Session, error) {
	return restore.Session{EntitlementID: f.ent, Status: "active", Source: "voucher", Username: "u", Password: "p"}, nil
}
func (f fakeRestorer) RotatePaymentPassword(context.Context, uuid.UUID) (restore.Session, error) {
	return restore.Session{EntitlementID: f.ent, Status: "active", Username: "u", Password: "p2"}, nil
}
func (f fakeRestorer) IssueToken(context.Context, uuid.UUID) (string, error) { return "t", nil }

type fakeDevices struct {
	ent []uuid.UUID
	mac []string
}

func (f *fakeDevices) DeviceRestored(_ context.Context, ent uuid.UUID, mac string) {
	f.ent = append(f.ent, ent)
	f.mac = append(f.mac, mac)
}

func TestRestoreFlowsReportTheDevice(t *testing.T) {
	ent := uuid.New()
	for _, c := range []struct {
		name string
		call func(h *Handler) http.HandlerFunc
	}{
		{"restore", func(h *Handler) http.HandlerFunc { return h.Restore }},
		{"rotate", func(h *Handler) http.HandlerFunc { return h.RestoreRotate }},
	} {
		dev := &fakeDevices{}
		h := NewHandler(nil, nil, nil, nil, fakeRestorer{ent: ent}).WithDeviceRestorer(dev)
		req := httptest.NewRequest(http.MethodPost, "/v1/portal/restore", strings.NewReader(`{"token":"tok","mac_address":"AA:AA:AA:AA:AE:01"}`))
		rec := httptest.NewRecorder()
		c.call(h)(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status %d %s", c.name, rec.Code, rec.Body.String())
		}
		if len(dev.ent) != 1 || dev.ent[0] != ent || dev.mac[0] != "AA:AA:AA:AA:AE:01" {
			t.Fatalf("%s: device hook %+v", c.name, dev)
		}
	}
}
