package platformadmin

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
	"github.com/salanium/syntropy/services/api/internal/registration"
)

// Company registration review (public "Register your company" applications).

var (
	ErrNotReviewable = errors.New("platformadmin: registration is not awaiting review")
)

// RegistrationStatuses are the filter values the list accepts.
var RegistrationStatuses = map[string]bool{
	"": true, "pending_verification": true, "pending_review": true, "approved": true, "rejected": true,
}

// RegistrationRow is one list entry. No phone or notes in the list.
type RegistrationRow struct {
	ID              uuid.UUID  `json:"id"`
	Status          string     `json:"status"`
	CompanyName     string     `json:"company_name"`
	ContactName     string     `json:"contact_name"`
	Email           string     `json:"email"`
	State           string     `json:"state"`
	City            string     `json:"city"`
	BusinessType    string     `json:"business_type"`
	ExpectedSites   string     `json:"expected_sites"`
	ExpectedRouters string     `json:"expected_routers"`
	EmailVerified   bool       `json:"email_verified"`
	CreatedAt       time.Time  `json:"created_at"`
	ReviewedAt      *time.Time `json:"reviewed_at"`
	OrgID           *uuid.UUID `json:"org_id"`
}

// Registration is the full application.
type Registration struct {
	ID              uuid.UUID  `json:"id"`
	Status          string     `json:"status"`
	CompanyName     string     `json:"company_name"`
	ContactName     string     `json:"contact_name"`
	Email           string     `json:"email"`
	PhoneE164       *string    `json:"phone_e164"`
	State           string     `json:"state"`
	City            string     `json:"city"`
	BusinessType    string     `json:"business_type"`
	ExpectedSites   string     `json:"expected_sites"`
	ExpectedRouters string     `json:"expected_routers"`
	HeardFrom       *string    `json:"heard_from"`
	Notes           *string    `json:"notes"`
	ConsentVersion  string     `json:"consent_version"`
	ConsentedAt     time.Time  `json:"consented_at"`
	MarketingOptIn  bool       `json:"marketing_opt_in"`
	EmailVerifiedAt *time.Time `json:"email_verified_at"`
	ReviewedBy      *string    `json:"reviewed_by_email"`
	ReviewedAt      *time.Time `json:"reviewed_at"`
	RejectReason    *string    `json:"reject_reason"`
	OrgID           *uuid.UUID `json:"org_id"`
	PlanID          *uuid.UUID `json:"plan_id"`
	CreatedAt       time.Time  `json:"created_at"`
}

// ListRegistrations returns one page and the filtered total.
func (s *Service) ListRegistrations(ctx context.Context, status, q string, limit, offset int) ([]RegistrationRow, int64, error) {
	rows, err := s.pool.Query(ctx, `SELECT * FROM platform_list_registrations($1, $2, $3, $4)`, status, q, limit, offset)
	if err != nil {
		return nil, 0, mapDBErr(err)
	}
	defer rows.Close()
	out := []RegistrationRow{}
	var total int64
	for rows.Next() {
		var r RegistrationRow
		if err := rows.Scan(&r.ID, &r.Status, &r.CompanyName, &r.ContactName, &r.Email, &r.State, &r.City,
			&r.BusinessType, &r.ExpectedSites, &r.ExpectedRouters, &r.EmailVerified, &r.CreatedAt,
			&r.ReviewedAt, &r.OrgID, &total); err != nil {
			return nil, 0, err
		}
		out = append(out, r)
	}
	return out, total, rows.Err()
}

// GetRegistration returns one application.
func (s *Service) GetRegistration(ctx context.Context, id uuid.UUID) (Registration, error) {
	var r Registration
	err := s.pool.QueryRow(ctx, `SELECT * FROM platform_get_registration($1)`, id).Scan(
		&r.ID, &r.Status, &r.CompanyName, &r.ContactName, &r.Email, &r.PhoneE164, &r.State, &r.City,
		&r.BusinessType, &r.ExpectedSites, &r.ExpectedRouters, &r.HeardFrom, &r.Notes, &r.ConsentVersion,
		&r.ConsentedAt, &r.MarketingOptIn, &r.EmailVerifiedAt, &r.ReviewedBy, &r.ReviewedAt,
		&r.RejectReason, &r.OrgID, &r.PlanID, &r.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Registration{}, ErrNotFound
	}
	if err != nil {
		return Registration{}, mapDBErr(err)
	}
	return r, nil
}

// RegistrationCounts returns the number of applications per status.
func (s *Service) RegistrationCounts(ctx context.Context) (map[string]int64, error) {
	rows, err := s.pool.Query(ctx, `SELECT * FROM platform_registration_counts()`)
	if err != nil {
		return nil, mapDBErr(err)
	}
	defer rows.Close()
	out := map[string]int64{"pending_verification": 0, "pending_review": 0, "approved": 0, "rejected": 0}
	for rows.Next() {
		var st string
		var n int64
		if err := rows.Scan(&st, &n); err != nil {
			return nil, err
		}
		out[st] = n
	}
	return out, rows.Err()
}

// ApproveInput is the approve body. CompanyName optionally corrects the
// applicant's spelling before the org is created.
type ApproveInput struct {
	PlanID      uuid.UUID `json:"plan_id"`
	CompanyName string    `json:"company_name,omitempty"`
}

// ApproveResult is the create-org result plus the application id.
type ApproveResult struct {
	CreateOrgResult
	RegistrationID uuid.UUID `json:"registration_id"`
}

// ApproveRegistration creates the org through the console create path
// (owner invite by email, or a one-time console link when mail is off) and
// closes the application.
func (s *Service) ApproveRegistration(ctx context.Context, actor, id uuid.UUID, in ApproveInput) (ApproveResult, error) {
	reg, err := s.GetRegistration(ctx, id)
	if err != nil {
		return ApproveResult{}, err
	}
	if reg.Status != "pending_review" {
		return ApproveResult{}, ErrNotReviewable
	}
	name := strings.TrimSpace(in.CompanyName)
	if name == "" {
		name = reg.CompanyName
	}
	res, err := s.CreateOrg(ctx, actor, CreateOrgInput{
		Name:       name,
		OwnerEmail: reg.Email,
		OwnerName:  reg.ContactName,
		PlanID:     in.PlanID,
	})
	if err != nil {
		return ApproveResult{}, err
	}
	if err := s.outcome(ctx, `SELECT syntropy_platform_registration_approved($1, $2, $3, $4)`,
		actor, id, res.OrgID, in.PlanID); err != nil {
		// The org exists and the owner is invited; only the link back failed
		// (a concurrent decision). Report it, do not undo the org.
		slog.Error("registration approve link failed", "registration_id", id, "org_id", res.OrgID, "error", err)
		if errors.Is(err, ErrInvalidInput) {
			return ApproveResult{}, ErrNotReviewable
		}
		return ApproveResult{}, err
	}
	return ApproveResult{CreateOrgResult: res, RegistrationID: id}, nil
}

// RejectInput is the reject body. Reason is internal; ShareReason copies it
// into the applicant's email.
type RejectInput struct {
	Reason      string `json:"reason"`
	Notify      bool   `json:"notify"`
	ShareReason bool   `json:"share_reason"`
}

// RejectRegistration closes an open application. The applicant is emailed
// only when mail is on, the reviewer asked for it, and the address was
// confirmed (no mail to addresses nobody has verified).
func (s *Service) RejectRegistration(ctx context.Context, actor, id uuid.UUID, in RejectInput) (bool, error) {
	reason := strings.TrimSpace(in.Reason)
	if len(reason) < 3 || len(reason) > 500 {
		return false, ErrInvalidInput
	}
	reg, err := s.GetRegistration(ctx, id)
	if err != nil {
		return false, err
	}
	if reg.Status != "pending_review" && reg.Status != "pending_verification" {
		return false, ErrNotReviewable
	}
	var subj, body *string
	notify := in.Notify && reg.EmailVerifiedAt != nil && s.life != nil && s.life.EmailEnabled
	if notify {
		shared := ""
		if in.ShareReason {
			shared = reason
		}
		sb, bd := registration.RejectedEmail(reg.CompanyName, shared)
		subj, body = &sb, &bd
	}
	if err := s.outcome(ctx, `SELECT syntropy_platform_registration_reject($1, $2, $3, $4, $5)`,
		actor, id, reason, subj, body); err != nil {
		if errors.Is(err, ErrInvalidInput) {
			return false, ErrNotReviewable
		}
		return false, err
	}
	return notify, nil
}

// ---- handlers ----

func pathRegistration(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "registrationId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "PLATFORM_INVALID_REQUEST", "invalid registration id")
		return uuid.Nil, false
	}
	return id, true
}

func writeRegistrationErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrNotReviewable):
		httpx.WriteError(w, http.StatusConflict, "REGISTRATION_NOT_REVIEWABLE", "This application has already been decided or is not ready for review.")
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "REGISTRATION_NOT_FOUND", "Application not found")
	default:
		writeLifecycleErr(w, err)
	}
}

// ListRegistrations handles GET /v1/platform/registrations?status=&q=.
func (h *Handler) ListRegistrations(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.principal(w, r); !ok {
		return
	}
	status := r.URL.Query().Get("status")
	if !RegistrationStatuses[status] {
		httpx.WriteError(w, http.StatusBadRequest, "PLATFORM_INVALID_REQUEST", "invalid status")
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if len(q) > 100 {
		q = q[:100]
	}
	limit, offset := pageParams(r)
	rows, total, err := h.svc.ListRegistrations(r.Context(), status, q, limit, offset)
	if err != nil {
		writeOrgErr(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"registrations": rows, "total": total, "limit": limit, "offset": offset,
		"email_enabled": h.svc.life != nil && h.svc.life.EmailEnabled,
	})
}

// RegistrationCounts handles GET /v1/platform/registrations/counts.
func (h *Handler) RegistrationCounts(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.principal(w, r); !ok {
		return
	}
	counts, err := h.svc.RegistrationCounts(r.Context())
	if err != nil {
		writeOrgErr(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"counts": counts})
}

// GetRegistration handles GET /v1/platform/registrations/{registrationId}.
func (h *Handler) GetRegistration(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.principal(w, r); !ok {
		return
	}
	id, ok := pathRegistration(w, r)
	if !ok {
		return
	}
	reg, err := h.svc.GetRegistration(r.Context(), id)
	if err != nil {
		writeRegistrationErr(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, reg)
}

// ApproveRegistration handles POST /v1/platform/registrations/{registrationId}/approve.
func (h *Handler) ApproveRegistration(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.principal(w, r)
	if !ok {
		return
	}
	id, ok := pathRegistration(w, r)
	if !ok {
		return
	}
	var in ApproveInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "PLATFORM_INVALID_REQUEST", "invalid json")
		return
	}
	res, err := h.svc.ApproveRegistration(r.Context(), actor.UserID, id, in)
	if err != nil {
		writeRegistrationErr(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusCreated, res)
}

// RejectRegistration handles POST /v1/platform/registrations/{registrationId}/reject.
func (h *Handler) RejectRegistration(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.principal(w, r)
	if !ok {
		return
	}
	id, ok := pathRegistration(w, r)
	if !ok {
		return
	}
	var in RejectInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "PLATFORM_INVALID_REQUEST", "invalid json")
		return
	}
	notified, err := h.svc.RejectRegistration(r.Context(), actor.UserID, id, in)
	if err != nil {
		writeRegistrationErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true, "notified": notified})
}
