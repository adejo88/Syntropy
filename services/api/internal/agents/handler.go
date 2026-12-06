package agents

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/auditlog"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/customeraccounts"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
	"github.com/salanium/syntropy/services/api/internal/platform/middleware"
	"github.com/salanium/syntropy/services/api/internal/platformbilling"
	"github.com/salanium/syntropy/services/api/internal/ratelimit"
)

var agentLoginLimit = ratelimit.New(20, time.Minute)
var agentPINLimit = ratelimit.New(5, 15*time.Minute)

// Handler serves agent admin + agent-auth routes.
type Handler struct {
	svc *Service
}

// NewHandler constructs agents Handler.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// Login POST /v1/auth/agent/login
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	if !agentLoginLimit.Allow("ip:" + r.RemoteAddr) {
		h.svc.recordAudit(r.Context(), auditlog.Event{
			Action:   "auth.agent_login",
			Outcome:  auditlog.OutcomeDenied,
			Reason:   "AGENT_LOGIN_THROTTLED",
			Metadata: map[string]any{},
		})
		httpx.WriteError(w, http.StatusTooManyRequests, "RATE_LIMITED", "Too many login attempts")
		return
	}
	var req struct {
		Phone string  `json:"phone"`
		PIN   string  `json:"pin"`
		OrgID *string `json:"org_id"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil || req.Phone == "" || req.PIN == "" {
		httpx.WriteError(w, http.StatusBadRequest, "AUTH_INVALID_REQUEST", "phone and pin required")
		return
	}
	var org *uuid.UUID
	if req.OrgID != nil && *req.OrgID != "" {
		id, err := uuid.Parse(*req.OrgID)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "AUTH_INVALID_REQUEST", "invalid org_id")
			return
		}
		org = &id
	}
	if agentPINLimit.Locked("pin:" + req.Phone) {
		h.svc.recordAudit(r.Context(), auditlog.Event{
			Action:   "auth.agent_login",
			Outcome:  auditlog.OutcomeDenied,
			Reason:   "AGENT_PIN_LOCKED",
			Metadata: map[string]any{"phone": req.Phone},
		})
		httpx.WriteError(w, http.StatusTooManyRequests, "RATE_LIMITED", "PIN locked; try later")
		return
	}
	tok, exp, agent, err := h.svc.LoginAgent(r.Context(), req.Phone, req.PIN, org)
	if err != nil {
		if errors.Is(err, ErrAuth) {
			agentPINLimit.Record("pin:" + req.Phone)
			h.svc.recordAudit(r.Context(), auditlog.Event{
				Action:   "auth.agent_login",
				Outcome:  auditlog.OutcomeFailure,
				Reason:   "AGENT_INVALID_PIN",
				Metadata: map[string]any{"phone": req.Phone},
			})
			httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Invalid credentials")
			return
		}
		if errors.Is(err, ErrInvalidInput) {
			// Ambiguous phone across orgs with no org_id in the request.
			h.svc.recordAudit(r.Context(), auditlog.Event{
				Action:   "auth.agent_login",
				Outcome:  auditlog.OutcomeFailure,
				Reason:   "AGENT_LOGIN_AMBIGUOUS_ORG",
				Metadata: map[string]any{"phone": req.Phone},
			})
		}
		httpx.WriteError(w, http.StatusBadRequest, "AUTH_INVALID_REQUEST", err.Error())
		return
	}
	orgID := agent.OrgID
	h.svc.recordAudit(auth.WithResolvedOrg(r.Context(), orgID), auditlog.Event{
		OrgID:        &orgID,
		ActorAgentID: &agent.ID,
		ActorType:    auditlog.ActorAgent,
		Action:       "auth.agent_login",
		Metadata:     map[string]any{"phone": req.Phone},
	})
	var orgName string
	_ = h.svc.pool.QueryRow(r.Context(), `SELECT name FROM organizations WHERE id=$1`, orgID).Scan(&orgName)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"access_token": tok,
		"token_type":   "Bearer",
		"expires_in":   exp,
		"agent": map[string]any{
			"id": agent.ID, "org_id": agent.OrgID, "name": agent.Name, "phone": agent.Phone,
			"wallet_balance_kobo": agent.WalletBalanceKobo,
			"org_name":            strings.TrimSpace(orgName),
		},
	})
}

// List GET /v1/agents. Wallet balances are owner/admin only. An agent's own
// login response still includes that agent's balance.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	if !auth.CanWriteOrg(c.Role) {
		httpx.WriteError(w, http.StatusForbidden, "AUTH_FORBIDDEN", "Insufficient role")
		return
	}
	items, err := h.svc.ListAgents(r.Context(), c.OrgID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "list agents failed")
		return
	}
	if items == nil {
		items = []Agent{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

// Create POST /v1/agents
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	var req struct {
		Name  string `json:"name"`
		Phone string `json:"phone"`
		PIN   string `json:"pin"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "AGENT_INVALID_REQUEST", "invalid json")
		return
	}
	a, err := h.svc.CreateAgent(r.Context(), c.OrgID, c.Role, req.Name, req.Phone, req.PIN)
	if err != nil {
		writeAgentErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, a)
}

// TopUp POST /v1/agents/{agentId}/wallet/topup
func (h *Handler) TopUp(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	agentID, err := uuid.Parse(chi.URLParam(r, "agentId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "AGENT_INVALID_REQUEST", "invalid agent id")
		return
	}
	var req struct {
		FundingMethod     string `json:"funding_method"`
		EvidenceReference string `json:"evidence_reference"`
		AmountKobo        int64  `json:"amount_kobo"`
		IdempotencyKey    string `json:"idempotency_key"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "AGENT_INVALID_REQUEST", "invalid json")
		return
	}
	if req.IdempotencyKey == "" {
		req.IdempotencyKey = r.Header.Get("Idempotency-Key")
	}
	bal, err := h.svc.WalletTopUp(r.Context(), c.OrgID, agentID, c.UserID, c.Role, req.AmountKobo, req.IdempotencyKey, FundingEvidence{Method: req.FundingMethod, Reference: req.EvidenceReference})
	if err != nil {
		if errors.Is(err, ErrForbidden) || errors.Is(err, ErrNotFound) || errors.Is(err, ErrInvalidInput) || errors.Is(err, ErrConflict) || errors.Is(err, ErrInsufficientFunds) {
			writeAgentErr(w, err)
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"wallet_balance_kobo": bal})
}

// IssueVouchers POST /v1/agents/{agentId}/vouchers/batches
func (h *Handler) IssueVouchers(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	// member admin OR agent self
	agentID, err := uuid.Parse(chi.URLParam(r, "agentId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "AGENT_INVALID_REQUEST", "invalid agent id")
		return
	}
	if c.Typ == "agent" && c.UserID != agentID {
		httpx.WriteError(w, http.StatusForbidden, "AUTH_FORBIDDEN", "agent may only issue for self")
		return
	}
	if c.Typ == "member" && !auth.CanWriteOrg(c.Role) {
		httpx.WriteError(w, http.StatusForbidden, "AUTH_FORBIDDEN", "Insufficient role")
		return
	}
	var req struct {
		PackageID      string         `json:"package_id"`
		Quantity       int            `json:"quantity"`
		UnitPriceKobo  int64          `json:"unit_price_kobo"`
		IdempotencyKey string         `json:"idempotency_key"`
		Format         map[string]any `json:"format"`
		MaxRedemptions int            `json:"max_redemptions"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "AGENT_INVALID_REQUEST", "invalid json")
		return
	}
	pkgID, err := uuid.Parse(req.PackageID)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "AGENT_INVALID_REQUEST", "package_id required")
		return
	}
	if req.IdempotencyKey == "" {
		req.IdempotencyKey = r.Header.Get("Idempotency-Key")
	}
	var by *uuid.UUID
	if c.Typ == "member" {
		by = &c.UserID
	}
	format, _ := ParseCodeFormat(req.Format)
	batchID, codes, err := h.svc.IssueBatch(r.Context(), c.OrgID, agentID, pkgID, req.Quantity, req.UnitPriceKobo, by, req.IdempotencyKey, format, req.MaxRedemptions)
	if err != nil {
		if platformbilling.WriteHTTP(w, err) {
			return
		}
		if errors.Is(err, ErrForbidden) || errors.Is(err, ErrNotFound) || errors.Is(err, ErrPackageNotFound) || errors.Is(err, ErrPackageInactive) || errors.Is(err, ErrInvalidInput) || errors.Is(err, ErrConflict) || errors.Is(err, ErrInsufficientFunds) {
			writeAgentErr(w, err)
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{
		"batch_id": batchID,
		"vouchers": codes,
		"print": map[string]any{
			"format": "escpos_lines",
			"lines":  printLines(codes),
		},
	})
}

// IssueOrgVouchers POST /v1/vouchers/batches — owner/manager issue without agent wallet debit.
func (h *Handler) IssueOrgVouchers(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	if c.Typ != "member" || !auth.CanWriteOrg(c.Role) {
		httpx.WriteError(w, http.StatusForbidden, "AUTH_FORBIDDEN", "Insufficient role")
		return
	}
	var req struct {
		PackageID      string         `json:"package_id"`
		Quantity       int            `json:"quantity"`
		UnitPriceKobo  int64          `json:"unit_price_kobo"`
		IdempotencyKey string         `json:"idempotency_key"`
		Format         map[string]any `json:"format"`
		MaxRedemptions int            `json:"max_redemptions"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "AGENT_INVALID_REQUEST", "invalid json")
		return
	}
	pkgID, err := uuid.Parse(req.PackageID)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "AGENT_INVALID_REQUEST", "package_id required")
		return
	}
	if req.IdempotencyKey == "" {
		req.IdempotencyKey = r.Header.Get("Idempotency-Key")
	}
	by := c.UserID
	format, _ := ParseCodeFormat(req.Format)
	batchID, codes, err := h.svc.IssueOrgBatch(r.Context(), c.OrgID, pkgID, req.Quantity, req.UnitPriceKobo, &by, req.IdempotencyKey, format, req.MaxRedemptions)
	if err != nil {
		if platformbilling.WriteHTTP(w, err) {
			return
		}
		if errors.Is(err, ErrNotFound) || errors.Is(err, ErrPackageNotFound) || errors.Is(err, ErrPackageInactive) || errors.Is(err, ErrInvalidInput) || errors.Is(err, ErrConflict) {
			writeAgentErr(w, err)
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{
		"batch_id": batchID,
		"vouchers": codes,
		"print": map[string]any{
			"format": "escpos_lines",
			"lines":  printLines(codes),
		},
	})
}

// ListVouchers GET /v1/vouchers
func (h *Handler) ListVouchers(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	status := r.URL.Query().Get("status")
	items, err := h.svc.ListVouchers(r.Context(), c.OrgID, status, 100)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "list vouchers failed")
		return
	}
	if items == nil {
		items = []VoucherListItem{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

// IssueSpecial POST /v1/vouchers/special
func (h *Handler) IssueSpecial(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	if c.Typ != "member" || !auth.CanWriteOrg(c.Role) {
		httpx.WriteError(w, http.StatusForbidden, "AUTH_FORBIDDEN", "Insufficient role")
		return
	}
	var req struct {
		PackageID      string  `json:"package_id"`
		Code           string  `json:"code"`
		MaxRedemptions int     `json:"max_redemptions"`
		Note           string  `json:"note"`
		ExpiresAt      *string `json:"expires_at"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "AGENT_INVALID_REQUEST", "invalid json")
		return
	}
	pkgID, err := uuid.Parse(req.PackageID)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "AGENT_INVALID_REQUEST", "package_id required")
		return
	}
	var exp *time.Time
	if req.ExpiresAt != nil && *req.ExpiresAt != "" {
		t, err := time.Parse(time.RFC3339, *req.ExpiresAt)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "AGENT_INVALID_REQUEST", "expires_at must be RFC3339")
			return
		}
		exp = &t
	}
	by := c.UserID
	issued, err := h.svc.IssueSpecial(r.Context(), c.OrgID, pkgID, req.Code, req.MaxRedemptions, req.Note, exp, &by)
	if err != nil {
		writeAgentErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, issued)
}

// GetVoucher GET /v1/vouchers/{voucherId}
func (h *Handler) GetVoucher(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "voucherId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "AGENT_INVALID_REQUEST", "invalid voucher id")
		return
	}
	d, err := h.svc.GetVoucher(r.Context(), c.OrgID, id)
	if err != nil {
		writeAgentErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, d)
}

// VoidVoucher POST /v1/vouchers/{voucherId}/void
func (h *Handler) VoidVoucher(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "voucherId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "AGENT_INVALID_REQUEST", "invalid voucher id")
		return
	}
	if err := h.svc.VoidVoucher(r.Context(), c.OrgID, id, c.UserID, c.Role); err != nil {
		writeAgentErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"id": id, "status": "void"})
}

// PrintBatch GET /v1/voucher-batches/{batchId}/print — hints only after first issue
func (h *Handler) PrintBatch(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	batchID, err := uuid.Parse(chi.URLParam(r, "batchId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "AGENT_INVALID_REQUEST", "invalid batch id")
		return
	}
	if c.Typ != "member" || !auth.CanWriteOrg(c.Role) {
		httpx.WriteError(w, http.StatusForbidden, "AUTH_FORBIDDEN", "Insufficient role")
		return
	}
	items, err := h.svc.ListBatchVouchers(r.Context(), c.OrgID, batchID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "list batch failed")
		return
	}
	// This endpoint decrypts and returns unused voucher codes — a sensitive
	// read. Record who pulled them (the codes themselves never enter the log).
	h.svc.recordAudit(r.Context(), auditlog.Event{
		OrgID:       &c.OrgID,
		ActorUserID: &c.UserID,
		Action:      "voucher.code_reveal",
		EntityType:  "voucher_batch",
		EntityID:    &batchID,
		Metadata:    map[string]any{"items": len(items)},
	})
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"batch_id": batchID,
		"items":    items,
		"note":     "Unused vouchers include full codes when encrypted at issue time",
	})
}

// Redeem POST /v1/portal/redeem
func (h *Handler) Redeem(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Code       string `json:"code"`
		RouterSlug string `json:"router_slug"`
		MacAddress string `json:"mac_address"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "PORTAL_INVALID_REQUEST", "invalid json")
		return
	}
	codeKey := redeemCodeKey(req.Code)
	if blocked, reason := redeemBlocked(w, r, codeKey); blocked {
		// The throttle fires before any lookup, so there is no org to
		// attribute the denial to — it lands platform-scope.
		h.svc.auditRedeemAttempt(r.Context(), nil, auditlog.OutcomeDenied, reason, req.Code, req.RouterSlug, req.MacAddress, nil)
		return
	}
	res, err := h.svc.RedeemVoucher(r.Context(), req.Code, req.RouterSlug, req.MacAddress)
	if err != nil {
		if customeraccounts.WritePublicError(w, err) {
			return
		}
		if platformbilling.WriteHTTP(w, err) {
			return
		}
		e := redeemErrorFor(err)
		if e.code == "VOUCHER_TAKEOVER_LIMIT" {
			w.Header().Set("Retry-After", "60")
		}
		if e.countsAsFailure {
			redeemFailed(r, codeKey)
		}
		httpx.WriteError(w, e.status, e.code, e.message)
		return
	}
	redeemSucceeded(codeKey)
	httpx.WriteJSON(w, http.StatusOK, RedeemResponse(res))
}

type redeemError struct {
	status          int
	code            string
	message         string
	countsAsFailure bool // feeds the AAA-04 brute-force counters
}

// redeemErrorFor maps a RedeemVoucher error to its response. Only a wrong or
// foreign code counts as a guessing failure; a real code that is spent, bound
// to another phone, or bought at another location does not, so a customer
// retrying their own ticket cannot lock it.
func redeemErrorFor(err error) redeemError {
	switch {
	case errors.Is(err, ErrRateLimited):
		return redeemError{http.StatusTooManyRequests, "RATE_LIMITED", "Too many requests", false}
	case errors.Is(err, ErrNotFound):
		return redeemError{http.StatusNotFound, "VOUCHER_NOT_FOUND", "Invalid code", true}
	case errors.Is(err, ErrVoucherUsed):
		return redeemError{http.StatusConflict, "VOUCHER_USED", "This code is no longer valid", false}
	case errors.Is(err, ErrSessionExpired):
		return redeemError{http.StatusGone, "SESSION_EXPIRED", "Your session ended. Buy a plan or redeem a new voucher.", false}
	case errors.Is(err, ErrDeviceLocked):
		return redeemError{http.StatusForbidden, "VOUCHER_DEVICE_LOCKED", "This code is already in use on another phone.", false}
	case errors.Is(err, ErrTakeoverLimit):
		return redeemError{http.StatusTooManyRequests, "VOUCHER_TAKEOVER_LIMIT", "This code moved to a new phone a moment ago. Wait a minute and try again.", false}
	case errors.Is(err, ErrAllDevicesBusy):
		return redeemError{http.StatusConflict, "VOUCHER_ALL_DEVICES_ONLINE", "Every phone allowed on this code is online. Disconnect one and try again.", false}
	case errors.Is(err, ErrWrongSite):
		return redeemError{http.StatusForbidden, "VOUCHER_WRONG_SITE", "This code was bought for another location.", false}
	case errors.Is(err, ErrRedeemByPassed):
		return redeemError{http.StatusGone, "VOUCHER_REDEEM_BY", "This code expired before first use. Ask the attendant for a new one.", false}
	case errors.Is(err, ErrForbidden):
		return redeemError{http.StatusForbidden, "AUTH_FORBIDDEN", "This code is not valid on this hotspot", true}
	default:
		return redeemError{http.StatusUnprocessableEntity, "VOUCHER_REDEEM_FAILED", err.Error(), false}
	}
}

func printLines(codes []VoucherIssued) []string {
	lines := make([]string, 0, len(codes)+2)
	lines = append(lines, "=== SYNTROPY VOUCHERS ===")
	for _, c := range codes {
		lines = append(lines, c.Code+"  "+formatKobo(c.PriceKobo))
	}
	lines = append(lines, "Order in the network.")
	return lines
}

func formatKobo(k int64) string {
	return "NGN " + formatInt(k/100)
}

func formatInt(n int64) string {
	if n < 0 {
		return "-" + formatInt(-n)
	}
	s := ""
	for n >= 1000 {
		s = "," + pad3(n%1000) + s
		n /= 1000
	}
	return itoa(n) + s
}

func pad3(n int64) string {
	s := itoa(n)
	for len(s) < 3 {
		s = "0" + s
	}
	return s
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

func writeAgentErr(w http.ResponseWriter, err error) {
	if platformbilling.WriteHTTP(w, err) {
		return
	}
	switch {
	case errors.Is(err, ErrForbidden):
		httpx.WriteError(w, http.StatusForbidden, "AUTH_FORBIDDEN", "Insufficient role")
	case errors.Is(err, ErrPackageNotFound):
		httpx.WriteError(w, http.StatusNotFound, "PACKAGE_NOT_FOUND", "That plan was not found")
	case errors.Is(err, ErrPackageInactive):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "PACKAGE_INACTIVE", "That plan is unpublished. Publish it in Packages or pick an active plan.")
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "AGENT_NOT_FOUND", "Agent not found")
	case errors.Is(err, ErrConflict):
		httpx.WriteError(w, http.StatusConflict, "AGENT_CONFLICT", err.Error())
	case errors.Is(err, ErrInsufficientFunds):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "WALLET_INSUFFICIENT", "Insufficient wallet balance")
	case errors.Is(err, ErrInvalidInput):
		httpx.WriteError(w, http.StatusBadRequest, "AGENT_INVALID_REQUEST", "Invalid input")
	default:
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Agent operation failed")
	}
}
