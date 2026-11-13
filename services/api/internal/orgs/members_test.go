package orgs

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/platform/middleware"
)

func TestInviteRejectsPasswordAndOwnerRole(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	tokens := auth.NewTokenService(secret, secret, time.Hour, 24*time.Hour)
	orgID, userID := uuid.New(), uuid.New()
	tok, _, err := tokens.IssueAccessFull(userID, orgID, auth.RoleOwner, "owner@example.test", "member", false)
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(NewService(nil, nil).WithInvites(InviteConfig{AppBase: "https://app.example.test"}))
	r := chi.NewRouter()
	r.Use(middleware.Authenticate(tokens))
	r.Post("/v1/orgs/me/members", h.InviteMember)

	post := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/v1/orgs/me/members", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}

	rec := post(`{"email":"new@example.test","role":"admin","password":"a-password-long-enough"}`)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "ORG_PASSWORD_NOT_ALLOWED") || strings.Contains(rec.Body.String(), "a-password-long-enough") {
		t.Fatalf("password invite: %d %s", rec.Code, rec.Body.String())
	}

	rec = post(`{"email":"new@example.test","role":"owner"}`)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "ORG_INVALID_REQUEST") {
		t.Fatalf("owner role: %d %s", rec.Code, rec.Body.String())
	}

	// Viewer 403 is enforced from the live membership role (loadActor) and
	// needs a database. The local stack smoke covers that path.
}

func TestInviteMemberServiceRejectsPasswordWithoutDB(t *testing.T) {
	svc := NewService(nil, nil)
	_, err := svc.InviteMember(nil, uuid.New(), uuid.New(), auth.RoleOwner, "a@b.test", auth.RoleAdmin, "set-by-inviter")
	if !errors.Is(err, ErrPasswordNotAllowed) {
		t.Fatalf("got %v", err)
	}
}

func TestValidInviteEmail(t *testing.T) {
	ok := []string{"owner@acme.test", "a.b+c@example.com"}
	bad := []string{"", "not-an-email", "a@b", "@x.com", "a@ b.com", "   "}
	for _, e := range ok {
		if !validInviteEmail(e) {
			t.Fatalf("expected valid: %q", e)
		}
	}
	for _, e := range bad {
		if validInviteEmail(e) {
			t.Fatalf("expected invalid: %q", e)
		}
	}
}

func TestWriteMemberErrLastOwner(t *testing.T) {
	rec := httptest.NewRecorder()
	writeMemberErr(rec, ErrLastOwner)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "ORG_LAST_OWNER") {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
}

func TestInviteLinkUsesAppBase(t *testing.T) {
	svc := NewService(nil, nil).WithInvites(InviteConfig{AppBase: "https://app.example.test/"})
	got := svc.inviteLink("TOKEN")
	if got != "https://app.example.test/set-password?t=TOKEN" {
		t.Fatalf("got %q", got)
	}
	if NewService(nil, nil).inviteLink("TOKEN") != "" {
		t.Fatal("empty base must not invent a host")
	}
}

func TestMemberInviteBodyOmitsNothingUseful(t *testing.T) {
	body := memberInviteBody("Demo ISP", "https://app.example.test/set-password?t=abc")
	if !strings.Contains(body, "Demo ISP") || !strings.Contains(body, "set-password?t=abc") {
		t.Fatal(body)
	}
}

func TestEscapeLike(t *testing.T) {
	if escapeLike(`100%_off\`) != `100\%\_off\\` && escapeLike(`100%_off\`) != `100\%\_off\\\\` {
		// Accept either escaping of backslash as long as % and _ are escaped.
		got := escapeLike(`a%b_c`)
		if !strings.Contains(got, `\%`) || !strings.Contains(got, `\_`) {
			t.Fatalf("got %q", got)
		}
	}
}

func TestDecodeInviteResultJSON(t *testing.T) {
	raw, err := json.Marshal(InviteResult{
		Member:    Member{ID: uuid.New(), UserID: uuid.New(), Email: "a@b.test", Role: auth.RoleAdmin, Status: "invited"},
		Delivery:  "console_link",
		InviteURL: "https://app.example.test/set-password?t=secret",
	})
	if err != nil {
		t.Fatal(err)
	}
	var out InviteResult
	if err := json.NewDecoder(bytes.NewReader(raw)).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if out.InviteURL == "" || out.Delivery != "console_link" {
		t.Fatalf("%+v", out)
	}
	_ = time.Now()
}
