package auth

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/salanium/syntropy/services/api/internal/auditlog"
	"github.com/salanium/syntropy/services/api/internal/identity"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
	"github.com/salanium/syntropy/services/api/internal/ratelimit"
)

var loginLimit = ratelimit.New(20, time.Minute)

// accountLockout is the per-account limit (FR-49): five consecutive failed
// passwords or authenticator codes lock that email for 15 minutes, doubling up
// to an hour. It keys on the account, not the caller, so rotating IPs or
// forwarding headers does not reset it. Process-local, like loginLimit.
var accountLockout = ratelimit.NewFailureBackoff(5, 100, 15*time.Minute, time.Hour, 50000)

func accountKey(email string) string {
	return "acct:" + strings.ToLower(strings.TrimSpace(email))
}

// Handler serves /v1/auth/* routes.
type Handler struct {
	svc *Service
	idp identity.Provider
}

// NewHandler constructs an auth Handler.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// WithIdentity routes login, refresh, and logout through Authula.
// A nil provider refuses those calls.
func (h *Handler) WithIdentity(p identity.Provider) *Handler {
	h.idp = p
	return h
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	TOTPCode string `json:"totp_code,omitempty"`
}

type refreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

type logoutRequest struct {
	RefreshToken string `json:"refresh_token"`
}

// Login handles POST /v1/auth/login.
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	if !loginLimit.Allow("ip:" + r.RemoteAddr) {
		h.svc.RecordAudit(r.Context(), auditlog.Event{
			Action:   "auth.login",
			Outcome:  auditlog.OutcomeDenied,
			Reason:   "LOGIN_THROTTLED",
			Metadata: map[string]any{},
		})
		httpx.WriteError(w, http.StatusTooManyRequests, "RATE_LIMITED", "Too many login attempts")
		return
	}
	var req loginRequest
	if err := httpx.DecodeJSON(r, &req); err != nil || req.Email == "" || req.Password == "" {
		httpx.WriteError(w, http.StatusBadRequest, "AUTH_INVALID_REQUEST", "email and password are required")
		return
	}
	acct := accountKey(req.Email)
	if accountLockout.Locked(acct) {
		h.svc.RecordAudit(r.Context(), auditlog.Event{
			Action:   "auth.login",
			Outcome:  auditlog.OutcomeDenied,
			Reason:   "ACCOUNT_LOCKED",
			Metadata: map[string]any{"email": req.Email},
		})
		if d := accountLockout.RetryAfter(acct); d > 0 {
			w.Header().Set("Retry-After", strconv.Itoa(int(d.Seconds())+1))
		}
		httpx.WriteError(w, http.StatusTooManyRequests, "ACCOUNT_LOCKED", "Too many failed sign-ins for this account. Try again later.")
		return
	}
	// plat only when this login comes from the platform origin.
	allowPlat := AdminOriginRequest(r)
	pair, err := h.login(r.Context(), req.Email, req.Password, req.TOTPCode, allowPlat)
	if err != nil {
		switch {
		case errors.Is(err, ErrMFARequired), errors.Is(err, ErrMFAInvalid):
			code, reason := "MFA_REQUIRED", "MFA_REQUIRED"
			if errors.Is(err, ErrMFAInvalid) {
				code, reason = "MFA_INVALID", "MFA_INVALID"
				accountLockout.Record(acct)
			}
			h.svc.RecordAudit(r.Context(), auditlog.Event{
				Action:   "auth.login",
				Outcome:  auditlog.OutcomeFailure,
				Reason:   reason,
				Metadata: map[string]any{"email": req.Email},
			})
			httpx.WriteError(w, http.StatusUnauthorized, code, "Authenticator code required")
		case errors.Is(err, identity.ErrProviderUnavailable):
			h.svc.RecordAudit(r.Context(), auditlog.Event{
				Action:   "auth.login",
				Outcome:  auditlog.OutcomeFailure,
				Reason:   "AUTH_PROVIDER_UNAVAILABLE",
				Metadata: map[string]any{"email": req.Email},
			})
			httpx.WriteError(w, http.StatusServiceUnavailable, "AUTH_PROVIDER_UNAVAILABLE", "authentication provider unavailable")
		case errors.Is(err, ErrInvalidCredentials), errors.Is(err, ErrUserDisabled), errors.Is(err, ErrMemberInactive), errors.Is(err, ErrOrgNotActive):
			// Failed logins are written outside any transaction and before
			// the response, so the evidence survives even though nothing
			// else happened (PCI DSS 10.2.1.4). No org is attributable on
			// a failed login — the row is platform-scope. ORG_NOT_ACTIVE
			// stays in the audit reason and is not the client code.
			h.svc.RecordAudit(r.Context(), auditlog.Event{
				Action:   "auth.login",
				Outcome:  auditlog.OutcomeFailure,
				Reason:   loginFailReason(err),
				Metadata: map[string]any{"email": req.Email},
			})
			if errors.Is(err, ErrInvalidCredentials) {
				accountLockout.Record(acct)
			}
			httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Invalid credentials")
		default:
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Login failed")
		}
		return
	}
	accountLockout.Reset(acct)
	orgID := pair.Member.OrgID
	userID := pair.Member.UserID
	h.svc.RecordAudit(WithResolvedOrg(r.Context(), orgID), auditlog.Event{
		OrgID:       &orgID,
		ActorUserID: &userID,
		Action:      "auth.login",
		Metadata:    map[string]any{"email": req.Email},
	})
	// Admin-origin login omits refresh_token when the cookie is the credential.
	h.writeTokens(w, r, pair, WantsRefreshCookie(r))
}

// loginFailReason maps a login sentinel to its audit reason code.
func loginFailReason(err error) string {
	switch {
	case errors.Is(err, ErrUserDisabled):
		return "AUTH_USER_DISABLED"
	case errors.Is(err, ErrMemberInactive):
		return "AUTH_MEMBER_INACTIVE"
	case errors.Is(err, ErrOrgNotActive):
		return "ORG_NOT_ACTIVE"
	default:
		return "AUTH_INVALID_CREDENTIALS"
	}
}

// Refresh handles POST /v1/auth/refresh.
func (h *Handler) Refresh(w http.ResponseWriter, r *http.Request) {
	if !loginLimit.Allow("refresh:" + r.RemoteAddr) {
		httpx.WriteError(w, http.StatusTooManyRequests, "RATE_LIMITED", "Too many refresh attempts")
		return
	}
	var req refreshRequest
	if err := decodeOptionalJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "AUTH_INVALID_REQUEST", "refresh_token is required")
		return
	}
	// A JSON refresh_token wins over the cookie and does not need the header.
	// plat stays false on that path so it cannot be replayed as the platform role.
	raw := strings.TrimSpace(req.RefreshToken)
	fromBody := raw != ""
	if !fromBody {
		c, err := r.Cookie(RefreshCookieName)
		if err != nil || strings.TrimSpace(c.Value) == "" {
			httpx.WriteError(w, http.StatusBadRequest, "AUTH_INVALID_REQUEST", "refresh_token is required")
			return
		}
		if strings.TrimSpace(r.Header.Get(ClientHeader)) == "" {
			httpx.WriteError(w, http.StatusForbidden, "AUTH_FORBIDDEN", "Platform client header required")
			return
		}
		// A non-admin Origin cannot store the replacement. Rotating now would
		// drop the new refresh token and hand the caller an access token.
		if !WantsRefreshCookie(r) {
			httpx.WriteError(w, http.StatusForbidden, "AUTH_FORBIDDEN", "Cookie refresh is not available for this origin")
			return
		}
		raw = c.Value
	}
	allowPlat := !fromBody && AdminOriginRequest(r)
	pair, err := h.refresh(r.Context(), raw, allowPlat)
	if err != nil {
		if errors.Is(err, identity.ErrProviderUnavailable) {
			h.svc.RecordAudit(r.Context(), auditlog.Event{
				Action:   "auth.refresh",
				Outcome:  auditlog.OutcomeFailure,
				Reason:   "AUTH_PROVIDER_UNAVAILABLE",
				Metadata: map[string]any{},
			})
			httpx.WriteError(w, http.StatusServiceUnavailable, "AUTH_PROVIDER_UNAVAILABLE", "authentication provider unavailable")
			return
		}
		if errors.Is(err, ErrInvalidRefresh) || errors.Is(err, ErrOrgNotActive) {
			// A rejected refresh token is replay or theft evidence; never
			// log the token itself, only the rejection. A non-active org
			// uses the same client response. ORG_NOT_ACTIVE is the audit
			// reason only.
			reason := "AUTH_INVALID_REFRESH"
			if errors.Is(err, ErrOrgNotActive) {
				reason = "ORG_NOT_ACTIVE"
			}
			h.svc.RecordAudit(r.Context(), auditlog.Event{
				Action:   "auth.refresh",
				Outcome:  auditlog.OutcomeFailure,
				Reason:   reason,
				Metadata: map[string]any{},
			})
			httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Invalid refresh token")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Refresh failed")
		return
	}
	// Cookie refresh omits refresh_token. JSON refresh still returns it.
	h.writeTokens(w, r, pair, !fromBody)
}

// Logout handles POST /v1/auth/logout. Bearer is optional. The cookie is
// cleared on an allowed call even when no access token is presented.
// Revoking the cookie requires the admin origin or X-Syntropy-Client.
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	var req logoutRequest
	_ = decodeOptionalJSON(r, &req) // body optional
	raw := strings.TrimSpace(req.RefreshToken)
	fromBody := raw != ""
	if !fromBody {
		if c, err := r.Cookie(RefreshCookieName); err == nil {
			raw = strings.TrimSpace(c.Value)
		}
		if raw != "" && !PlatformClientRequest(r) {
			httpx.WriteError(w, http.StatusForbidden, "AUTH_FORBIDDEN", "Platform client header required")
			return
		}
	}
	if err := h.logout(r.Context(), raw); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Logout failed")
		return
	}
	ClearRefreshCookie(w, r)
	if raw != "" {
		// Audit only when the caller presented a Bearer token we can parse.
		// A cookie-only logout still returns 204.
		if c, ok := bearerClaims(r, h.svc.Tokens()); ok {
			orgID, userID := c.OrgID, c.UserID
			h.svc.RecordAudit(r.Context(), auditlog.Event{
				OrgID:       &orgID,
				ActorUserID: &userID,
				Action:      "auth.logout",
			})
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

// writeTokens sets syntropy_refresh for the admin origin, or when Origin is
// absent and X-Syntropy-Client is set. It drops refresh_token when omitRefresh.
func (h *Handler) writeTokens(w http.ResponseWriter, r *http.Request, pair TokenPair, omitRefresh bool) {
	if WantsRefreshCookie(r) {
		SetRefreshCookie(w, r, pair.RefreshToken, h.svc.Tokens().RefreshTTL())
	}
	body := map[string]any{
		"access_token": pair.AccessToken,
		"token_type":   "Bearer",
		"expires_in":   pair.ExpiresIn,
		"member":       pair.Member,
	}
	if !omitRefresh {
		body["refresh_token"] = pair.RefreshToken
	}
	httpx.WriteJSON(w, http.StatusOK, body)
}

func decodeOptionalJSON(r *http.Request, dst any) error {
	if r.Body == nil {
		return nil
	}
	err := httpx.DecodeJSON(r, dst)
	if errors.Is(err, io.EOF) {
		return nil
	}
	return err
}

func bearerClaims(r *http.Request, tokens *TokenService) (*Claims, bool) {
	header := r.Header.Get("Authorization")
	if !strings.HasPrefix(header, "Bearer ") {
		return nil, false
	}
	raw := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
	if raw == "" || tokens == nil {
		return nil, false
	}
	claims, err := tokens.ParseAccess(raw)
	if err != nil {
		return nil, false
	}
	return claims, true
}

func (h *Handler) login(ctx context.Context, email, password, totpCode string, allowPlat bool) (TokenPair, error) {
	if h.idp == nil {
		return TokenPair{}, identity.ErrProviderUnavailable
	}
	sess, err := h.idp.Login(ctx, identity.LoginCommand{
		Email:     email,
		Password:  password,
		TOTPCode:  totpCode,
		AllowPlat: allowPlat,
	})
	if err != nil {
		return TokenPair{}, authFromIdentity(err)
	}
	return pairFromSession(sess), nil
}

func (h *Handler) refresh(ctx context.Context, refreshToken string, allowPlat bool) (TokenPair, error) {
	if h.idp == nil {
		return TokenPair{}, identity.ErrProviderUnavailable
	}
	sess, err := h.idp.Refresh(ctx, identity.RefreshCommand{
		RefreshToken: refreshToken,
		AllowPlat:    allowPlat,
	})
	if err != nil {
		return TokenPair{}, authFromIdentity(err)
	}
	return pairFromSession(sess), nil
}

func (h *Handler) logout(ctx context.Context, refreshToken string) error {
	if strings.TrimSpace(refreshToken) == "" {
		return nil
	}
	if h.idp == nil {
		return identity.ErrProviderUnavailable
	}
	return h.idp.Logout(ctx, refreshToken)
}

func pairFromSession(sess identity.Session) TokenPair {
	return TokenPair{
		AccessToken:  sess.AccessToken,
		RefreshToken: sess.RefreshToken,
		ExpiresIn:    sess.ExpiresIn,
		Member: MemberInfo{
			UserID:          sess.Principal.UserID,
			OrgID:           sess.Principal.OrgID,
			Role:            Role(sess.Principal.Role),
			Email:           sess.Principal.Email,
			IsPlatformAdmin: sess.Principal.Plat,
		},
	}
}

func authFromIdentity(err error) error {
	switch {
	case errors.Is(err, identity.ErrInvalidCredentials):
		return ErrInvalidCredentials
	case errors.Is(err, identity.ErrMFARequired):
		return ErrMFARequired
	case errors.Is(err, identity.ErrMFAInvalid):
		return ErrMFAInvalid
	case errors.Is(err, identity.ErrInvalidRefresh):
		return ErrInvalidRefresh
	case errors.Is(err, identity.ErrOrgNotActive):
		return ErrOrgNotActive
	case errors.Is(err, identity.ErrMemberInactive):
		return ErrMemberInactive
	case errors.Is(err, identity.ErrUserDisabled):
		return ErrUserDisabled
	default:
		return err
	}
}
