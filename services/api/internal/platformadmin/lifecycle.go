package platformadmin

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/onboard"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
)

// Tenant lifecycle writes (FR-42 to FR-45).

// InviteTokenTTL is how long an owner invite link stays usable.
const InviteTokenTTL = 7 * 24 * time.Hour

var (
	ErrOwnerExists  = errors.New("platformadmin: owner email already has an account")
	ErrPlanNotFound = errors.New("platformadmin: plan not found")
	ErrNotMember    = errors.New("platformadmin: user is not an active member")
	ErrNotTrialing  = errors.New("platformadmin: subscription is not in trial")
	ErrNoLifecycle  = errors.New("platformadmin: org creation is not configured")
)

// Lifecycle is what the console needs to create tenants and send links.
type Lifecycle struct {
	Provisioner TenantProvisioner
	// AppBase is the tenant web origin; links go to AppBase+"/set-password".
	AppBase string
	// EmailEnabled is true when the deployment sends mail through Resend
	// (RESEND_API_KEY set). When false, links are returned to the console once.
	EmailEnabled bool
}

// WithLifecycle enables org creation and emailed links.
func (h *Handler) WithLifecycle(l Lifecycle) *Handler {
	h.svc.life = &l
	return h
}

// CreateOrgInput is the FR-42 body.
type CreateOrgInput struct {
	Name       string    `json:"name"`
	OwnerEmail string    `json:"owner_email"`
	OwnerName  string    `json:"owner_name"`
	PlanID     uuid.UUID `json:"plan_id"`
}

// CreateOrgResult says how the owner gets the invite. InviteURL is set only
// when email is off, and is shown once.
type CreateOrgResult struct {
	OrgID     uuid.UUID  `json:"org_id"`
	OwnerID   uuid.UUID  `json:"owner_user_id"`
	Delivery  string     `json:"delivery"`
	EmailID   *uuid.UUID `json:"email_id,omitempty"`
	InviteURL string     `json:"invite_url,omitempty"`
	ExpiresAt time.Time  `json:"expires_at"`
}

func normEmail(raw string) (string, bool) {
	e := strings.ToLower(strings.TrimSpace(raw))
	if len(e) > 254 {
		return "", false
	}
	addr, err := mail.ParseAddress(e)
	if err != nil || addr.Address != e {
		return "", false
	}
	return e, true
}

// CreateOrg provisions an org through the onboarding pipeline (no activation
// code), puts it on the plan, and invites the owner.
func (s *Service) CreateOrg(ctx context.Context, actor uuid.UUID, in CreateOrgInput) (CreateOrgResult, error) {
	if s.life == nil || s.life.Provisioner == nil {
		return CreateOrgResult{}, ErrNoLifecycle
	}
	name := strings.TrimSpace(in.Name)
	email, ok := normEmail(in.OwnerEmail)
	if !ok || len(name) < 2 || len(name) > 120 || in.PlanID == uuid.Nil {
		return CreateOrgResult{}, ErrInvalidInput
	}
	plans, err := s.ListPlans(ctx)
	if err != nil {
		return CreateOrgResult{}, err
	}
	found := false
	for _, p := range plans {
		if p.ID == in.PlanID && p.Active {
			found = true
		}
	}
	if !found {
		return CreateOrgResult{}, ErrPlanNotFound
	}
	owner := strings.TrimSpace(in.OwnerName)
	if owner == "" {
		owner = name + " owner"
	}
	discard, err := randomToken()
	if err != nil {
		return CreateOrgResult{}, err
	}
	res, err := s.life.Provisioner.CreateOrganization(ctx, onboard.CreateRequest{
		OwnerName: owner,
		Email:     email,
		Password:  discard,
		OrgName:   name,
	})
	if errors.Is(err, onboard.ErrConflict) {
		return CreateOrgResult{}, ErrOwnerExists
	}
	if errors.Is(err, onboard.ErrInvalidInput) {
		return CreateOrgResult{}, ErrInvalidInput
	}
	if err != nil {
		return CreateOrgResult{}, fmt.Errorf("platformadmin: provision: %w", err)
	}
	var ownerID uuid.UUID
	if err := s.pool.QueryRow(ctx, `SELECT id FROM users WHERE email = $1`, email).Scan(&ownerID); err != nil {
		return CreateOrgResult{}, fmt.Errorf("platformadmin: owner lookup: %w", err)
	}
	raw, hash, err := newSetupToken()
	if err != nil {
		return CreateOrgResult{}, err
	}
	expires := time.Now().UTC().Add(InviteTokenTTL)
	link := s.setPasswordURL(raw)
	var subject, body *string
	if s.life.EmailEnabled {
		sub, txt := inviteEmail(name, link, expires)
		subject, body = &sub, &txt
	}
	var emailID *uuid.UUID
	if err := s.pool.QueryRow(ctx, `SELECT syntropy_platform_finish_create($1, $2, $3, $4, $5, $6, $7, $8)`,
		actor, res.OrgID, ownerID, in.PlanID, hash, expires, subject, body).Scan(&emailID); err != nil {
		return CreateOrgResult{}, mapDBErr(err)
	}
	out := CreateOrgResult{OrgID: res.OrgID, OwnerID: ownerID, ExpiresAt: expires, EmailID: emailID}
	if s.life.EmailEnabled {
		out.Delivery = "email"
	} else {
		out.Delivery = "console_link"
		out.InviteURL = link
	}
	return out, nil
}

func (s *Service) setPasswordURL(raw string) string {
	base := "http://localhost"
	if s.life != nil && s.life.AppBase != "" {
		base = s.life.AppBase
	}
	return strings.TrimRight(base, "/") + "/set-password?t=" + raw
}

func randomToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func inviteEmail(org, link string, expires time.Time) (string, string) {
	subject := "You're invited to run " + org + " on Syntropy"
	body := "Hello,\n\n" +
		"An account was created for you as the owner of " + org + " on Syntropy.\n\n" +
		"Choose your password here (the link works once and expires " + expires.Format("2 Jan 2006 15:04 MST") + "):\n" +
		link + "\n\n" +
		"If you did not expect this, ignore this email.\n"
	return subject, body
}

func resetEmail(link string, expires time.Time) (string, string) {
	subject := "Reset your Syntropy password"
	body := "Hello,\n\n" +
		"A Syntropy administrator issued a password reset for your account. Your current password keeps working until you use this link.\n\n" +
		"Choose a new password here (the link works once and expires " + expires.Format("2 Jan 2006 15:04 MST") + "):\n" +
		link + "\n\n" +
		"If you did not ask for this, contact support.\n"
	return subject, body
}

func outcomeErr(outcome string) error {
	switch outcome {
	case "ok":
		return nil
	case "not_found":
		return ErrNotFound
	case "invalid":
		return ErrInvalidInput
	case "protected":
		return ErrLiveOrg
	case "name_mismatch":
		return ErrNameMismatch
	case "not_member":
		return ErrNotMember
	case "not_trialing":
		return ErrNotTrialing
	default:
		return fmt.Errorf("platformadmin: outcome %s", outcome)
	}
}

func (s *Service) outcome(ctx context.Context, q string, args ...any) error {
	var o string
	if err := s.pool.QueryRow(ctx, q, args...).Scan(&o); err != nil {
		return mapDBErr(err)
	}
	return outcomeErr(o)
}

// UpdateOrg renames an org (FR-43).
func (s *Service) UpdateOrg(ctx context.Context, actor, org uuid.UUID, name string) error {
	return s.outcome(ctx, `SELECT syntropy_platform_update_org($1, $2, $3)`, actor, org, name)
}

// TransferOwner makes an active member the owner (FR-44).
func (s *Service) TransferOwner(ctx context.Context, actor, org, to uuid.UUID, confirm string) error {
	return s.outcome(ctx, `SELECT syntropy_platform_transfer_owner($1, $2, $3, $4)`, actor, org, to, confirm)
}

// ExtendTrial moves trial_ends_at forward (FR-45).
func (s *Service) ExtendTrial(ctx context.Context, actor, org uuid.UUID, days int, reason string) error {
	return s.outcome(ctx, `SELECT syntropy_platform_extend_trial($1, $2, $3, $4)`, actor, org, days, reason)
}

// Comp makes the subscription operator-billed and active (FR-45).
func (s *Service) Comp(ctx context.Context, actor, org uuid.UUID, reason string) error {
	return s.outcome(ctx, `SELECT syntropy_platform_comp($1, $2, $3)`, actor, org, reason)
}

// EmailRow is a delivery-log entry. No body.
type EmailRow struct {
	ID        uuid.UUID  `json:"id"`
	Kind      string     `json:"kind"`
	OrgID     *uuid.UUID `json:"org_id"`
	ToEmail   string     `json:"to_email"`
	Subject   string     `json:"subject"`
	Status    string     `json:"status"`
	Attempts  int        `json:"attempts"`
	LastError *string    `json:"last_error"`
	CreatedAt time.Time  `json:"created_at"`
	SentAt    *time.Time `json:"sent_at"`
}

// ListEmails returns one page of the delivery log and the filtered total.
func (s *Service) ListEmails(ctx context.Context, status string, limit, offset int) ([]EmailRow, int64, error) {
	rows, err := s.pool.Query(ctx, `SELECT * FROM platform_list_emails($1, $2, $3)`, status, limit, offset)
	if err != nil {
		return nil, 0, mapDBErr(err)
	}
	defer rows.Close()
	out := []EmailRow{}
	var total int64
	for rows.Next() {
		var e EmailRow
		if err := rows.Scan(&e.ID, &e.Kind, &e.OrgID, &e.ToEmail, &e.Subject, &e.Status, &e.Attempts, &e.LastError, &e.CreatedAt, &e.SentAt, &total); err != nil {
			return nil, 0, err
		}
		out = append(out, e)
	}
	return out, total, rows.Err()
}

// ---- handlers ----

func writeLifecycleErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrOwnerExists):
		httpx.WriteError(w, http.StatusConflict, "OWNER_EXISTS", "That email already has an account. Add them to an org from the org app instead.")
	case errors.Is(err, ErrPlanNotFound):
		httpx.WriteError(w, http.StatusBadRequest, "PLAN_NOT_FOUND", "Pick an active plan")
	case errors.Is(err, ErrNotMember):
		httpx.WriteError(w, http.StatusConflict, "NOT_ACTIVE_MEMBER", "The new owner must be an active member of this organization")
	case errors.Is(err, ErrNotTrialing):
		httpx.WriteError(w, http.StatusConflict, "NOT_TRIALING", "Only a trialing, pending or past-due subscription can be extended")
	case errors.Is(err, ErrNoLifecycle):
		httpx.WriteError(w, http.StatusServiceUnavailable, "CREATE_UNAVAILABLE", "Organization creation is not configured")
	case errors.Is(err, ErrInvalidInput):
		httpx.WriteError(w, http.StatusBadRequest, "PLATFORM_INVALID_REQUEST", "Check the fields and try again")
	default:
		writeOrgErr(w, err)
	}
}

// CreateOrg handles POST /v1/platform/orgs.
func (h *Handler) CreateOrg(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.principal(w, r)
	if !ok {
		return
	}
	var in CreateOrgInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "PLATFORM_INVALID_REQUEST", "invalid json")
		return
	}
	res, err := h.svc.CreateOrg(r.Context(), actor.UserID, in)
	if err != nil {
		writeLifecycleErr(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusCreated, res)
}

// UpdateOrg handles PATCH /v1/platform/orgs/{orgId}.
func (h *Handler) UpdateOrg(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.principal(w, r)
	if !ok {
		return
	}
	org, ok := pathOrg(w, r)
	if !ok {
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "PLATFORM_INVALID_REQUEST", "invalid json")
		return
	}
	if err := h.svc.UpdateOrg(r.Context(), actor.UserID, org, body.Name); err != nil {
		writeLifecycleErr(w, err)
		return
	}
	h.GetOrg(w, r)
}

// TransferOwner handles POST /v1/platform/orgs/{orgId}/owner.
func (h *Handler) TransferOwner(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.principal(w, r)
	if !ok {
		return
	}
	org, ok := pathOrg(w, r)
	if !ok {
		return
	}
	var body struct {
		UserID      uuid.UUID `json:"user_id"`
		ConfirmName string    `json:"confirm_name"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil || body.UserID == uuid.Nil {
		httpx.WriteError(w, http.StatusBadRequest, "PLATFORM_INVALID_REQUEST", "user_id and confirm_name are required")
		return
	}
	if err := h.svc.TransferOwner(r.Context(), actor.UserID, org, body.UserID, body.ConfirmName); err != nil {
		writeLifecycleErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true, "owner_user_id": body.UserID})
}

// ExtendTrial handles POST /v1/platform/orgs/{orgId}/subscription/extend.
func (h *Handler) ExtendTrial(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.principal(w, r)
	if !ok {
		return
	}
	org, ok := pathOrg(w, r)
	if !ok {
		return
	}
	var body struct {
		Days   int    `json:"days"`
		Reason string `json:"reason"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "PLATFORM_INVALID_REQUEST", "invalid json")
		return
	}
	if err := h.svc.ExtendTrial(r.Context(), actor.UserID, org, body.Days, body.Reason); err != nil {
		writeLifecycleErr(w, err)
		return
	}
	h.GetSubscription(w, r)
}

// Comp handles POST /v1/platform/orgs/{orgId}/subscription/comp.
func (h *Handler) Comp(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.principal(w, r)
	if !ok {
		return
	}
	org, ok := pathOrg(w, r)
	if !ok {
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "PLATFORM_INVALID_REQUEST", "invalid json")
		return
	}
	if err := h.svc.Comp(r.Context(), actor.UserID, org, body.Reason); err != nil {
		writeLifecycleErr(w, err)
		return
	}
	h.GetSubscription(w, r)
}

// ListEmails handles GET /v1/platform/emails?status=.
// email_enabled is true only when both RESEND_API_KEY and SYNTROPY_EMAIL_FROM are set.
func (h *Handler) ListEmails(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.principal(w, r); !ok {
		return
	}
	status := r.URL.Query().Get("status")
	switch status {
	case "", "queued", "sending", "sent", "failed":
	default:
		httpx.WriteError(w, http.StatusBadRequest, "PLATFORM_INVALID_REQUEST", "invalid status")
		return
	}
	limit, offset := pageParams(r)
	rows, total, err := h.svc.ListEmails(r.Context(), status, limit, offset)
	if err != nil {
		writeOrgErr(w, err)
		return
	}
	enabled := h.svc.life != nil && h.svc.life.EmailEnabled
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"emails":        rows,
		"total":         total,
		"limit":         limit,
		"offset":        offset,
		"email_enabled": enabled,
	})
}
