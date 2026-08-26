package portal

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/acctsync"
	"github.com/salanium/syntropy/services/api/internal/fleet"
	"github.com/salanium/syntropy/services/api/internal/packages"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
)

// CaptiveMediaType is the exact RFC 8908 media type (NOT application/captive+json).
const CaptiveMediaType = "application/captive-portal+json"

// RouterResolver resolves a portal slug to its router (satisfied by *fleet.Service).
type RouterResolver interface {
	ResolveRouterBySlug(ctx context.Context, slug string) (fleet.Router, string, error)
}

// PackageLister reports purchasable packages for an org (satisfied by *packages.Service).
type PackageLister interface {
	ListActiveForOrg(ctx context.Context, orgID uuid.UUID) ([]packages.Package, error)
}

// CaptiveSession is one candidate entitlement bound to a device MAC.
type CaptiveSession struct {
	EntitlementID uuid.UUID
	Status        string
	ExpiresAt     time.Time
	BytesUsed     int64
	BytesLimit    *int64 // nil = unlimited
}

// SessionLookup finds entitlement candidates for a normalized device MAC.
type SessionLookup interface {
	ByMAC(ctx context.Context, orgID, routerID uuid.UUID, mac string) ([]CaptiveSession, error)
	// ByIP finds candidates by the client's hotspot-side IP (radacct framedipaddress).
	// Used as fallback when RFC 8910 Option 114 probes arrive without ?mac=.
	ByIP(ctx context.Context, orgID, routerID uuid.UUID, ip string) ([]CaptiveSession, error)
}

// CaptiveHandler serves GET /v1/captive/{routerSlug} (RFC 8908 state document).
// Reachable pre-auth through the walled garden; devices are identified by an
// explicit ?mac= because client traffic is NAT'd by the MikroTik upstream.
type CaptiveHandler struct {
	routers    RouterResolver
	pkgs       PackageLister
	sessions   SessionLookup
	portalBase string
	rl         *rateLimiter
}

// NewCaptiveHandler constructs the RFC 8908 endpoint handler.
func NewCaptiveHandler(routers RouterResolver, pkgs PackageLister, sessions SessionLookup, portalBase string) *CaptiveHandler {
	return &CaptiveHandler{
		routers:    routers,
		pkgs:       pkgs,
		sessions:   sessions,
		portalBase: portalBase,
		rl:         newRateLimiter(60, time.Minute),
	}
}

// PGSessions reads session_bindings/entitlements from Postgres.
type PGSessions struct {
	pool *pgxpool.Pool
}

// NewPGSessions constructs the Postgres-backed session lookup.
func NewPGSessions(pool *pgxpool.Pool) *PGSessions { return &PGSessions{pool: pool} }

// ByMAC returns candidate bindings freshest-first; validity is decided by the caller.
func (s *PGSessions) ByMAC(ctx context.Context, orgID, routerID uuid.UUID, mac string) ([]CaptiveSession, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT e.id, e.status, e.expires_at, e.bytes_used, e.bytes_limit
		FROM session_bindings sb
		JOIN entitlements e ON e.id = sb.entitlement_id
		WHERE sb.mac_address = $1::macaddr AND e.org_id = $2 AND e.router_id = $3
		ORDER BY e.expires_at DESC
		LIMIT 8
	`, mac, orgID, routerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CaptiveSession
	for rows.Next() {
		var cs CaptiveSession
		if err := rows.Scan(&cs.EntitlementID, &cs.Status, &cs.ExpiresAt, &cs.BytesUsed, &cs.BytesLimit); err != nil {
			return nil, err
		}
		out = append(out, cs)
	}
	return out, rows.Err()
}

// ByIP returns candidates matched via the radacct framedipaddress (hotspot-side
// DHCP IP). Used when the RFC 8910 Option 114 probe arrives without ?mac=.
func (s *PGSessions) ByIP(ctx context.Context, orgID, routerID uuid.UUID, ip string) ([]CaptiveSession, error) {
	if ip == "" {
		return nil, nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT e.id, e.status, e.expires_at, e.bytes_used, e.bytes_limit
		FROM session_bindings sb
		JOIN entitlements e ON e.id = sb.entitlement_id
		JOIN radacct ra ON ra.username = sb.radius_username
		     AND ra.acctstoptime IS NULL
		     AND ra.framedipaddress = $1::inet
		WHERE e.org_id = $2 AND e.router_id = $3
		ORDER BY e.expires_at DESC
		LIMIT 4
	`, ip, orgID, routerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CaptiveSession
	for rows.Next() {
		var cs CaptiveSession
		if err := rows.Scan(&cs.EntitlementID, &cs.Status, &cs.ExpiresAt, &cs.BytesUsed, &cs.BytesLimit); err != nil {
			return nil, err
		}
		out = append(out, cs)
	}
	return out, rows.Err()
}

// captiveResponse uses exact RFC 8908 field names.
type captiveResponse struct {
	Captive          bool   `json:"captive"`
	UserPortalURL    string `json:"user-portal-url,omitempty"`
	CanExtendSession bool   `json:"can-extend-session,omitempty"`
	SecondsRemaining *int64 `json:"seconds-remaining,omitempty"`
	BytesRemaining   *int64 `json:"bytes-remaining,omitempty"`
}

// State handles GET /v1/captive/{routerSlug}.
func (h *CaptiveHandler) State(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "routerSlug")
	if !h.rl.allow("captive:" + r.RemoteAddr + ":" + slug) {
		httpx.WriteError(w, http.StatusTooManyRequests, "RATE_LIMITED", "Too many requests")
		return
	}
	rt, _, err := h.routers.ResolveRouterBySlug(r.Context(), slug)
	if err != nil {
		if errors.Is(err, fleet.ErrNotFound) {
			httpx.WriteError(w, http.StatusNotFound, "PORTAL_NOT_FOUND", "Router not found")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "lookup failed")
		return
	}

	resp := captiveResponse{Captive: true, UserPortalURL: h.userPortalURL(rt)}

	macRaw := strings.TrimSpace(r.URL.Query().Get("mac"))
	if macRaw != "" {
		mac, err := normalizeMAC(macRaw)
		if err != nil {
			// Deliberately generic: never echo the raw input back.
			httpx.WriteError(w, http.StatusBadRequest, "PORTAL_INVALID_REQUEST", "invalid mac parameter")
			return
		}
		if h.sessions != nil {
			cands, err := h.sessions.ByMAC(r.Context(), rt.OrgID, rt.ID, mac)
			if err != nil {
				httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "session lookup failed")
				return
			}
			now := time.Now().UTC()
			for _, cs := range cands {
				if captiveSessionValid(cs, now) {
					fillAuthenticatedState(&resp, cs, now)
					break
				}
			}
		}
	} else if h.sessions != nil {
		// RFC 8910 Option 114 probes arrive without ?mac=. Fall back to IP-based
		// lookup using the client's observed address (which is the hotspot-side
		// DHCP IP before NAT) matched against radacct.framedipaddress.
		clientIP := strings.TrimSpace(r.RemoteAddr)
		if i := strings.LastIndex(clientIP, ":"); i > 0 {
			clientIP = clientIP[:i]
		}
		clientIP = strings.Trim(clientIP, "[]")
		if clientIP != "" {
			cands, err := h.sessions.ByIP(r.Context(), rt.OrgID, rt.ID, clientIP)
			if err == nil {
				now := time.Now().UTC()
				for _, cs := range cands {
					if captiveSessionValid(cs, now) {
						fillAuthenticatedState(&resp, cs, now)
						break
					}
				}
			}
		}
	}

	// can-extend-session on captive answers reflects whether buying a plan is possible;
	// authenticated answers are always extendable via the portal's Buy Plan tab.
	if resp.Captive && h.pkgs != nil {
		items, err := h.pkgs.ListActiveForOrg(r.Context(), rt.OrgID)
		if err == nil {
			resp.CanExtendSession = len(items) > 0
		}
	}

	h.writeState(w, r, resp)
}

// userPortalURL prefers the configured public portal base; falls back to the host
// of the router hotspot login base URL when that points at a public host.
func (h *CaptiveHandler) userPortalURL(rt fleet.Router) string {
	base := strings.TrimRight(strings.TrimSpace(h.portalBase), "/")
	if base == "" && rt.HotspotLoginBaseURL != nil {
		if u, err := url.Parse(strings.TrimSpace(*rt.HotspotLoginBaseURL)); err == nil &&
			(u.Scheme == "http" || u.Scheme == "https") && u.Host != "" {
			u.Path, u.RawQuery, u.Fragment = "", "", ""
			base = strings.TrimRight(u.String(), "/")
		}
	}
	if base == "" || rt.PortalSlug == "" {
		return ""
	}
	return base + "/p/" + rt.PortalSlug
}

// captiveSessionValid mirrors restore.LoadSession / agents.SessionStillValid:
// status active|grace, unexpired, quota not exhausted.
func captiveSessionValid(cs CaptiveSession, now time.Time) bool {
	if cs.Status != "active" && cs.Status != "grace" {
		return false
	}
	if !cs.ExpiresAt.After(now) {
		return false
	}
	return !acctsync.QuotaExhausted(cs.BytesUsed, cs.BytesLimit)
}

func fillAuthenticatedState(resp *captiveResponse, cs CaptiveSession, now time.Time) {
	resp.Captive = false
	resp.CanExtendSession = true
	secs := int64(cs.ExpiresAt.Sub(now).Seconds())
	if secs < 0 {
		secs = 0
	}
	resp.SecondsRemaining = &secs
	if cs.BytesLimit != nil {
		rem := *cs.BytesLimit - cs.BytesUsed
		if rem < 0 {
			rem = 0
		}
		resp.BytesRemaining = &rem
	}
}

// writeState emits the RFC 8908 document with no-store caching and a strong ETag
// derived from the body (entitlement id + expires_at + bytes_used feed it via the
// content), so RFC 8908 §3.3 revalidation gets cheap 304s in both states.
func (h *CaptiveHandler) writeState(w http.ResponseWriter, r *http.Request, resp captiveResponse) {
	body, err := json.Marshal(resp)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "encode failed")
		return
	}
	sum := sha256.Sum256(body)
	etag := `"` + hex.EncodeToString(sum[:]) + `"`
	w.Header().Set("Content-Type", CaptiveMediaType+"; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("ETag", etag)
	if ifNoneMatchMatches(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(append(body, '\n'))
}

func ifNoneMatchMatches(header, etag string) bool {
	header = strings.TrimSpace(header)
	if header == "" {
		return false
	}
	if header == "*" {
		return true
	}
	for _, part := range strings.Split(header, ",") {
		part = strings.TrimSpace(part)
		part = strings.TrimPrefix(part, "W/")
		if part == etag {
			return true
		}
	}
	return false
}

// normalizeMAC accepts AA:BB:CC:DD:EE:FF, RouterOS AA-BB-CC-DD-EE-FF, bare hex,
// any case — output is the lowercase colon form Postgres macaddr stores.
// Error messages never contain the raw input.
func normalizeMAC(raw string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.ReplaceAll(s, "-", ":")
	var parts []string
	switch {
	case strings.Contains(s, ":"):
		parts = strings.Split(s, ":")
	case len(s) == 12:
		for i := 0; i < 12; i += 2 {
			parts = append(parts, s[i:i+2])
		}
	default:
		return "", errors.New("mac must have 6 octets")
	}
	if len(parts) != 6 {
		return "", fmt.Errorf("mac must have 6 octets, got %d", len(parts))
	}
	for _, p := range parts {
		if len(p) != 2 {
			return "", errors.New("mac octet must be 2 hex digits")
		}
		if _, err := strconv.ParseUint(p, 16, 8); err != nil {
			return "", errors.New("mac octet must be hex")
		}
	}
	return strings.Join(parts, ":"), nil
}
