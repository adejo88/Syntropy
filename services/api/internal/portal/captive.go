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
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/acctsync"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/fleet"
	"github.com/salanium/syntropy/services/api/internal/packages"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
	"github.com/salanium/syntropy/services/api/internal/radiuswriter"
	"github.com/salanium/syntropy/services/api/internal/voucherhash"
)

// CaptiveMediaType is the exact RFC 8908 media type (NOT application/captive+json).
const CaptiveMediaType = "application/captive-portal+json"

// RouterResolver resolves a portal slug to its router (satisfied by *fleet.Service).
type RouterResolver interface {
	ResolveRouterBySlug(ctx context.Context, slug string) (fleet.Router, string, error)
}

// PackageLister reports purchasable packages for a router's site (satisfied by *packages.Service).
type PackageLister interface {
	ListActiveForOrg(ctx context.Context, orgID, siteID uuid.UUID) ([]packages.Package, error)
}

// CaptiveSession is one candidate entitlement bound to a device MAC.
type CaptiveSession struct {
	EntitlementID uuid.UUID
	Status        string
	ExpiresAt     time.Time
	BytesUsed     int64
	BytesLimit    *int64 // nil = unlimited
}

// DetailedSession has comprehensive stats for an active entitlement.
type DetailedSession struct {
	EntitlementID    uuid.UUID  `json:"entitlement_id"`
	Status           string     `json:"status"`
	Source           string     `json:"source,omitempty"`
	ServiceType      string     `json:"service_type"`
	PlanName         string     `json:"plan_name,omitempty"`
	RateLimit        string     `json:"rate_limit,omitempty"`
	StartsAt         time.Time  `json:"starts_at"`
	ExpiresAt        time.Time  `json:"expires_at"`
	DurationSec      int64      `json:"duration_sec,omitempty"`
	BytesUsed        int64      `json:"bytes_used"`
	BytesLimit       *int64     `json:"bytes_limit,omitempty"`
	FupRateLimit     *string    `json:"fup_rate_limit,omitempty"`
	FupThreshold     *int64     `json:"fup_threshold_bytes,omitempty"`
	SharedUsers      int        `json:"shared_users"`
	MacAddress       string     `json:"mac_address,omitempty"`
	FramedIP         string     `json:"framed_ip,omitempty"`
	RadiusUsername   string     `json:"radius_username,omitempty"`
	NasIdentifier    string     `json:"nas_identifier,omitempty"`
	RouterName       string     `json:"router_name,omitempty"`
	SiteName         string     `json:"site_name,omitempty"`
	SessionTimeSec   *int64     `json:"session_time_sec,omitempty"`
	InputOctets      *int64     `json:"input_octets,omitempty"`
	OutputOctets     *int64     `json:"output_octets,omitempty"`
	AcctStartTime    *time.Time `json:"acct_start_time,omitempty"`
	LastAccountingAt *time.Time `json:"last_accounting_at,omitempty"`
	UsageAsOf        *time.Time `json:"usage_as_of,omitempty"`
	UsageFreshness   string     `json:"usage_freshness"`
	NetworkState     string     `json:"network_state"`
	Online           bool       `json:"online"`
}

// SessionLookup finds entitlement candidates for a normalized device MAC.
type SessionLookup interface {
	ByMAC(ctx context.Context, orgID, routerID uuid.UUID, mac string) ([]CaptiveSession, error)
	// ByIP finds candidates by the client's hotspot-side IP (radacct framedipaddress).
	// Used as fallback when RFC 8910 Option 114 probes arrive without ?mac=.
	ByIP(ctx context.Context, orgID, routerID uuid.UUID, ip string) ([]CaptiveSession, error)
	DetailedByMAC(ctx context.Context, orgID, routerID uuid.UUID, mac string) (*DetailedSession, error)
	DetailedByIP(ctx context.Context, orgID, routerID uuid.UUID, ip string) (*DetailedSession, error)
	DetailedByToken(ctx context.Context, orgID, routerID uuid.UUID, token string) (*DetailedSession, error)
	DetailedByCode(ctx context.Context, orgID, routerID uuid.UUID, code string) (*DetailedSession, error)
	DetailedGrantsByCode(ctx context.Context, orgID, routerID uuid.UUID, code string) ([]DetailedSession, error)
}

// CaptiveHandler serves GET /v1/captive/{routerSlug} (RFC 8908 state document)
// and GET /v1/portal/{routerSlug}/session/stats (User session statistics).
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
	pool       *pgxpool.Pool
	codes      *voucherhash.Hasher
	freshAfter time.Duration
}

// NewPGSessions constructs the Postgres-backed session lookup. codes hashes
// voucher codes for the by-code lookup; nil falls back to matching only the
// pre-D4 bare digest, which finds no keyed row.
func NewPGSessions(pool *pgxpool.Pool, codes *voucherhash.Hasher) *PGSessions {
	return &PGSessions{pool: pool, codes: codes, freshAfter: 150 * time.Second}
}

// WithFreshAfter sets the live-session accounting window.
func (s *PGSessions) WithFreshAfter(d time.Duration) *PGSessions {
	if d > 0 {
		s.freshAfter = d
	}
	return s
}

func (s *PGSessions) freshSQL() string {
	d := s.freshAfter
	if d <= 0 {
		d = 150 * time.Second
	}
	return fmt.Sprintf("make_interval(secs => %d)", int(d.Seconds()))
}

func (s *PGSessions) detailedSelect() string {
	return strings.Replace(detailedSessionSelect, "__FRESH_INTERVAL__", s.freshSQL(), 1)
}

// ByMAC returns candidate bindings freshest-first; validity is decided by the caller.
func (s *PGSessions) ByMAC(ctx context.Context, orgID, routerID uuid.UUID, mac string) ([]CaptiveSession, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT e.id, e.status, e.expires_at, e.bytes_used, e.bytes_limit
		FROM session_bindings sb
		JOIN entitlements e ON e.id = sb.entitlement_id
		WHERE sb.mac_address = $1::macaddr AND e.org_id = $2
			  AND e.router_id IN (
			      SELECT r2.id FROM routers r2
			      JOIN routers current ON current.org_id = r2.org_id AND current.site_id = r2.site_id
			      WHERE current.id = $3 AND current.org_id = $2
			  )
		  AND EXISTS (
		    -- "not captive" requires an OPEN RADIUS session: a redeem-time
		    -- binding alone must not authenticate the device (bench-verified
		    -- 2026-10-05: the UI trusted this and hid the Connect handoff).
		    SELECT 1 FROM radacct ra
		    WHERE ra.username = sb.radius_username AND ra.acctstoptime IS NULL
			      AND COALESCE(ra.acctupdatetime, ra.acctstarttime) > NOW() - `+s.freshSQL()+`
		  )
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
		     AND COALESCE(ra.acctupdatetime, ra.acctstarttime) > NOW() - `+s.freshSQL()+`
			     AND ra.framedipaddress = $1::inet
		WHERE e.org_id = $2
			  AND e.router_id IN (
			      SELECT r2.id FROM routers r2
			      JOIN routers current ON current.org_id = r2.org_id AND current.site_id = r2.site_id
			      WHERE current.id = $3 AND current.org_id = $2
			  )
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

const detailedSessionSelect = `
	SELECT
		e.id,
		e.status,
		e.source,
		e.service_type,
		COALESCE(e.package_snapshot->>'name', ''),
		COALESCE(e.package_snapshot->>'rate_limit', ''),
		e.starts_at,
		e.expires_at,
		COALESCE((e.package_snapshot->>'duration_sec')::bigint, 0),
		e.bytes_closed + COALESCE(open_usage.input_octets, 0) + COALESCE(open_usage.output_octets, 0),
		e.bytes_limit,
		e.package_snapshot->>'fup_rate_limit',
		(e.package_snapshot->>'fup_threshold_bytes')::bigint,
		COALESCE((e.package_snapshot->>'shared_users')::int, 1),
		COALESCE(ra.callingstationid, sb.mac_address::text, ''),
		COALESCE(ra.framedipaddress::text, sb.framed_ip::text, ''),
		COALESCE(sb.radius_username, COALESCE(e.radius_username, e.pppoe_username, '')),
		COALESCE(ra_router.nas_identifier, sb.nas_identifier, ''),
		COALESCE(r.name, ''),
		COALESCE(si.name, ''),
		ra.acctsessiontime,
		ra.acctinputoctets,
		ra.acctoutputoctets,
		ra.acctstarttime,
		COALESCE(ra.acctupdatetime, ra.acctstarttime),
		GREATEST(open_usage.last_observed_at, final_usage.last_observed_at),
		(ra.radacctid IS NOT NULL AND COALESCE(ra.acctupdatetime, ra.acctstarttime) > NOW() - __FRESH_INTERVAL__) AS online
	FROM entitlements e
	LEFT JOIN session_bindings sb ON sb.entitlement_id = e.id
	LEFT JOIN LATERAL (
		SELECT radacctid, acctsessionid, acctsessiontime, acctinputoctets, acctoutputoctets,
		       framedipaddress, callingstationid, acctstarttime, acctupdatetime, nasipaddress
		FROM radacct
		WHERE username = COALESCE(sb.radius_username, COALESCE(e.radius_username, e.pppoe_username, ''))
		  AND acctstoptime IS NULL
		ORDER BY acctstarttime DESC NULLS LAST
		LIMIT 1
	) ra ON true
	LEFT JOIN routers ra_router ON ra_router.org_id = e.org_id
		AND host(ra_router.wg_allowed_ip) = host(ra.nasipaddress)
	LEFT JOIN routers r ON r.id = COALESCE(ra_router.id, sb.nas_id, e.router_id)
	LEFT JOIN sites si ON si.id = COALESCE(e.site_id, r.site_id)
	LEFT JOIN LATERAL (
		SELECT SUM(COALESCE(acctinputoctets, 0)) AS input_octets,
		       SUM(COALESCE(acctoutputoctets, 0)) AS output_octets,
		       MAX(COALESCE(acctupdatetime, acctstarttime)) AS last_observed_at
		FROM radacct
		WHERE username = COALESCE(sb.radius_username, COALESCE(e.radius_username, e.pppoe_username, ''))
		  AND acctstoptime IS NULL
	) open_usage ON true
	LEFT JOIN LATERAL (
		SELECT MAX(last_observed_at) AS last_observed_at
		FROM entitlement_usage_sessions WHERE entitlement_id = e.id
	) final_usage ON true
`

func scanDetailedSession(row pgx.Row) (*DetailedSession, error) {
	var ds DetailedSession
	var pkgName, rateLimit, mac, framedIP, radUser, nasID, routerName, siteName string
	var fupRate *string
	var fupThresh *int64
	var sharedUsers int
	var durSec int64
	var online bool

	err := row.Scan(
		&ds.EntitlementID,
		&ds.Status,
		&ds.Source,
		&ds.ServiceType,
		&pkgName,
		&rateLimit,
		&ds.StartsAt,
		&ds.ExpiresAt,
		&durSec,
		&ds.BytesUsed,
		&ds.BytesLimit,
		&fupRate,
		&fupThresh,
		&sharedUsers,
		&mac,
		&framedIP,
		&radUser,
		&nasID,
		&routerName,
		&siteName,
		&ds.SessionTimeSec,
		&ds.InputOctets,
		&ds.OutputOctets,
		&ds.AcctStartTime,
		&ds.LastAccountingAt,
		&ds.UsageAsOf,
		&online,
	)
	if err != nil {
		return nil, err
	}
	ds.PlanName = pkgName
	ds.RateLimit = rateLimit
	ds.DurationSec = durSec
	ds.FupRateLimit = fupRate
	ds.FupThreshold = fupThresh
	ds.SharedUsers = sharedUsers
	ds.MacAddress = mac
	ds.FramedIP = framedIP
	ds.RadiusUsername = radUser
	ds.NasIdentifier = nasID
	ds.RouterName = routerName
	ds.SiteName = siteName
	ds.Online = online
	switch {
	case online:
		ds.NetworkState = "online"
		ds.UsageFreshness = "live"
	case ds.LastAccountingAt != nil:
		ds.NetworkState = "accounting_delayed"
		ds.UsageFreshness = "delayed"
	case ds.UsageAsOf != nil:
		ds.NetworkState = "plan_active"
		ds.UsageFreshness = "final"
	default:
		ds.NetworkState = "plan_active"
		ds.UsageFreshness = "unavailable"
	}
	return &ds, nil
}

// DetailedByMAC returns detailed session for a device MAC.
func (s *PGSessions) DetailedByMAC(ctx context.Context, orgID, routerID uuid.UUID, mac string) (*DetailedSession, error) {
	query := s.detailedSelect() + `
		WHERE e.org_id = $1 AND e.customer_account_id IS NULL
		  AND (sb.mac_address = $2::macaddr OR replace(lower(ra.callingstationid), '-', ':') = $2)
		  AND e.router_id IN (
		      SELECT r2.id FROM routers r2
		      JOIN routers current ON current.org_id = r2.org_id AND current.site_id = r2.site_id
		      WHERE current.id = $3 AND current.org_id = $1
		  )
		  AND e.status IN ('active', 'grace')
		ORDER BY e.expires_at DESC
		LIMIT 1
	`
	row := s.pool.QueryRow(ctx, query, orgID, mac, routerID)
	ds, err := scanDetailedSession(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return ds, err
}

// DetailedByCode returns the newest grant for compatibility. New callers use
// DetailedGrantsByCode so earlier redemptions remain visible.
func (s *PGSessions) DetailedByCode(ctx context.Context, orgID, routerID uuid.UUID, code string) (*DetailedSession, error) {
	grants, err := s.DetailedGrantsByCode(ctx, orgID, routerID, code)
	if err != nil {
		return nil, err
	}
	for i := range grants {
		if grants[i].Status == "active" || grants[i].Status == "grace" {
			return &grants[i], nil
		}
	}
	return nil, nil
}

// DetailedGrantsByCode returns every grant created by a shared voucher in the
// current site, including stopped commercial history. The caller decides which
// grant is currently usable; no grant is hidden by latest-redemption ordering.
func (s *PGSessions) DetailedGrantsByCode(ctx context.Context, orgID, routerID uuid.UUID, code string) ([]DetailedSession, error) {
	norm := radiuswriter.NormalizeVoucherCode(code)
	if norm == "" {
		return nil, nil
	}
	keyed := voucherhash.LegacyHash(norm)
	if s.codes != nil {
		h, err := s.codes.CodeHash(orgID, norm)
		if err != nil {
			return nil, err
		}
		keyed = h
	}
	query := s.detailedSelect() + `
		JOIN vouchers v ON v.org_id = e.org_id AND (v.redeemed_entitlement_id = e.id OR (e.source = 'voucher' AND e.source_id = v.id))
		WHERE e.org_id = $1 AND e.customer_account_id IS NULL
		  AND v.code_hash IN ($2, $3)
		  AND e.router_id IN (
		      SELECT r2.id FROM routers r2
		      JOIN routers current ON current.org_id = r2.org_id AND current.site_id = r2.site_id
		      WHERE current.id = $4 AND current.org_id = $1
		  )
		ORDER BY e.expires_at DESC, e.id
	`
	rows, err := s.pool.Query(ctx, query, orgID, keyed, voucherhash.LegacyHash(norm), routerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	grants := make([]DetailedSession, 0)
	for rows.Next() {
		ds, err := scanDetailedSession(rows)
		if err != nil {
			return nil, err
		}
		grants = append(grants, *ds)
	}
	return grants, rows.Err()
}

// DetailedByIP returns detailed session matched by IP.
func (s *PGSessions) DetailedByIP(ctx context.Context, orgID, routerID uuid.UUID, ip string) (*DetailedSession, error) {
	if ip == "" {
		return nil, nil
	}
	query := s.detailedSelect() + `
		WHERE e.org_id = $1 AND e.customer_account_id IS NULL
		  AND (ra.framedipaddress = $2::inet OR sb.framed_ip = $2::inet)
		  AND e.router_id IN (
		      SELECT r2.id FROM routers r2
		      JOIN routers current ON current.org_id = r2.org_id AND current.site_id = r2.site_id
		      WHERE current.id = $3 AND current.org_id = $1
		  )
		  AND e.status IN ('active', 'grace')
		ORDER BY e.expires_at DESC
		LIMIT 1
	`
	row := s.pool.QueryRow(ctx, query, orgID, ip, routerID)
	ds, err := scanDetailedSession(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return ds, err
}

// DetailedByToken returns detailed session matched by restore token.
func (s *PGSessions) DetailedByToken(ctx context.Context, orgID, routerID uuid.UUID, token string) (*DetailedSession, error) {
	if token == "" {
		return nil, nil
	}
	sum := sha256.Sum256([]byte(token))
	query := s.detailedSelect() + `
		WHERE e.org_id = $1 AND e.customer_account_id IS NULL
		  AND e.restore_token_hash = $2
		  AND e.router_id IN (
		      SELECT r2.id FROM routers r2
		      JOIN routers current ON current.org_id = r2.org_id AND current.site_id = r2.site_id
		      WHERE current.id = $3 AND current.org_id = $1
		  )
		  AND e.status IN ('active', 'grace')
		ORDER BY e.expires_at DESC
		LIMIT 1
	`
	row := s.pool.QueryRow(ctx, query, orgID, sum[:], routerID)
	ds, err := scanDetailedSession(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return ds, err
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
	r = r.WithContext(auth.WithResolvedOrg(r.Context(), rt.OrgID))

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
		clientIP := strings.TrimSpace(r.URL.Query().Get("ip"))
		if clientIP == "" {
			clientIP = clientIPFromRequest(r)
		}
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
		items, err := h.pkgs.ListActiveForOrg(r.Context(), rt.OrgID, rt.SiteID)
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

// SessionStatsResponse is the rich status document for user session dashboards.
type SessionStatsResponse struct {
	Connected        bool              `json:"connected"`
	Status           string            `json:"status,omitempty"`
	PlanName         string            `json:"plan_name,omitempty"`
	ServiceType      string            `json:"service_type,omitempty"`
	RateLimit        string            `json:"rate_limit,omitempty"`
	Source           string            `json:"source,omitempty"`
	StartsAt         *time.Time        `json:"starts_at,omitempty"`
	ExpiresAt        *time.Time        `json:"expires_at,omitempty"`
	SecondsRemaining *int64            `json:"seconds_remaining,omitempty"`
	SecondsTotal     *int64            `json:"seconds_total,omitempty"`
	BytesUsed        int64             `json:"bytes_used"`
	BytesLimit       *int64            `json:"bytes_limit,omitempty"`
	BytesRemaining   *int64            `json:"bytes_remaining,omitempty"`
	UsageFreshness   string            `json:"usage_freshness"`
	FupRateLimit     *string           `json:"fup_rate_limit,omitempty"`
	FupActive        bool              `json:"fup_active"`
	MacAddress       string            `json:"mac_address,omitempty"`
	FramedIP         string            `json:"framed_ip,omitempty"`
	RadiusUsername   string            `json:"radius_username,omitempty"`
	CanExtendSession bool              `json:"can_extend_session"`
	SharedUsers      int               `json:"shared_users,omitempty"`
	SessionTimeSec   *int64            `json:"session_time_sec,omitempty"`
	InputOctets      *int64            `json:"input_octets,omitempty"`
	OutputOctets     *int64            `json:"output_octets,omitempty"`
	TotalOctets      int64             `json:"total_octets"`
	Online           bool              `json:"online"`
	NetworkState     string            `json:"network_state"`
	LastAccountingAt *time.Time        `json:"last_accounting_at,omitempty"`
	UsageAsOf        *time.Time        `json:"usage_as_of,omitempty"`
	RouterName       string            `json:"router_name,omitempty"`
	SiteName         string            `json:"site_name,omitempty"`
	Grants           []DetailedSession `json:"grants,omitempty"`
}

// SessionStats handles GET /v1/portal/{routerSlug}/session/stats.
func (h *CaptiveHandler) SessionStats(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "routerSlug")
	if !h.rl.allow("stats:" + r.RemoteAddr + ":" + slug) {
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
	r = r.WithContext(auth.WithResolvedOrg(r.Context(), rt.OrgID))

	canExtend := true
	if h.pkgs != nil {
		items, err := h.pkgs.ListActiveForOrg(r.Context(), rt.OrgID, rt.SiteID)
		if err == nil {
			canExtend = len(items) > 0
		}
	}

	now := time.Now().UTC()
	var ds *DetailedSession
	var codeGrants []DetailedSession

	// 1. Prioritize ?token= if provided (restore token)
	rawToken := strings.TrimSpace(r.URL.Query().Get("token"))
	if rawToken != "" && h.sessions != nil {
		ds, err = h.sessions.DetailedByToken(r.Context(), rt.OrgID, rt.ID, rawToken)
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "token session lookup failed")
			return
		}
	}

	// 2. Check ?code= if provided (voucher code)
	rawCode := strings.TrimSpace(r.URL.Query().Get("code"))
	if ds == nil && rawCode != "" && h.sessions != nil {
		codeGrants, err = h.sessions.DetailedGrantsByCode(r.Context(), rt.OrgID, rt.ID, rawCode)
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "code session lookup failed")
			return
		}
		for i := range codeGrants {
			if detailedSessionValid(&codeGrants[i], now) {
				ds = &codeGrants[i]
				break
			}
		}
	}

	// 3. Fall back to ?mac=
	macRaw := strings.TrimSpace(r.URL.Query().Get("mac"))
	if ds == nil && macRaw != "" && h.sessions != nil {
		mac, err := normalizeMAC(macRaw)
		if err == nil {
			ds, err = h.sessions.DetailedByMAC(r.Context(), rt.OrgID, rt.ID, mac)
			if err != nil {
				httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "mac session lookup failed")
				return
			}
		}
	}

	// 4. Fall back to ?ip= or client IP (X-Forwarded-For, X-Real-IP, RemoteAddr)
	if ds == nil && h.sessions != nil {
		clientIP := strings.TrimSpace(r.URL.Query().Get("ip"))
		if clientIP == "" {
			clientIP = clientIPFromRequest(r)
		}
		if clientIP != "" {
			ds, _ = h.sessions.DetailedByIP(r.Context(), rt.OrgID, rt.ID, clientIP)
		}
	}

	// If no session found or session is not valid
	if ds == nil || !detailedSessionValid(ds, now) {
		w.Header().Set("Cache-Control", "no-store")
		httpx.WriteJSON(w, http.StatusOK, SessionStatsResponse{
			Connected:        false,
			CanExtendSession: canExtend,
			NetworkState:     "unknown",
			UsageFreshness:   "unavailable",
			Grants:           codeGrants,
		})
		return
	}

	// Compute stats
	secsRemaining := int64(ds.ExpiresAt.Sub(now).Seconds())
	if secsRemaining < 0 {
		secsRemaining = 0
	}

	var bytesRemaining *int64
	if ds.BytesLimit != nil {
		rem := *ds.BytesLimit - ds.BytesUsed
		if rem < 0 {
			rem = 0
		}
		bytesRemaining = &rem
	}

	fupActive := false
	if ds.FupThreshold != nil && *ds.FupThreshold > 0 && ds.BytesUsed >= *ds.FupThreshold {
		fupActive = true
	}

	var totalOctets int64
	if ds.InputOctets != nil {
		totalOctets += *ds.InputOctets
	}
	if ds.OutputOctets != nil {
		totalOctets += *ds.OutputOctets
	}
	if totalOctets == 0 {
		totalOctets = ds.BytesUsed
	}

	var secTotal *int64
	if ds.DurationSec > 0 {
		secTotal = &ds.DurationSec
	} else if !ds.StartsAt.IsZero() {
		tot := int64(ds.ExpiresAt.Sub(ds.StartsAt).Seconds())
		if tot > 0 {
			secTotal = &tot
		}
	}

	resp := SessionStatsResponse{
		Connected:        true,
		Status:           ds.Status,
		PlanName:         ds.PlanName,
		ServiceType:      ds.ServiceType,
		RateLimit:        ds.RateLimit,
		Source:           ds.Source,
		StartsAt:         &ds.StartsAt,
		ExpiresAt:        &ds.ExpiresAt,
		SecondsRemaining: &secsRemaining,
		SecondsTotal:     secTotal,
		BytesUsed:        ds.BytesUsed,
		BytesLimit:       ds.BytesLimit,
		BytesRemaining:   bytesRemaining,
		UsageFreshness:   ds.UsageFreshness,
		FupRateLimit:     ds.FupRateLimit,
		FupActive:        fupActive,
		MacAddress:       ds.MacAddress,
		FramedIP:         ds.FramedIP,
		RadiusUsername:   ds.RadiusUsername,
		CanExtendSession: canExtend,
		SharedUsers:      ds.SharedUsers,
		SessionTimeSec:   ds.SessionTimeSec,
		InputOctets:      ds.InputOctets,
		OutputOctets:     ds.OutputOctets,
		TotalOctets:      totalOctets,
		Online:           ds.Online,
		NetworkState:     ds.NetworkState,
		LastAccountingAt: ds.LastAccountingAt,
		UsageAsOf:        ds.UsageAsOf,
		RouterName:       ds.RouterName,
		SiteName:         ds.SiteName,
		Grants:           codeGrants,
	}

	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, resp)
}

func detailedSessionValid(ds *DetailedSession, now time.Time) bool {
	if ds == nil {
		return false
	}
	if ds.Status != "active" && ds.Status != "grace" {
		return false
	}
	if !ds.ExpiresAt.After(now) {
		return false
	}
	return !acctsync.QuotaExhausted(ds.BytesUsed, ds.BytesLimit)
}

func clientIPFromRequest(r *http.Request) string {
	xf := strings.TrimSpace(r.Header.Get("X-Forwarded-For"))
	if xf != "" {
		parts := strings.Split(xf, ",")
		if len(parts) > 0 {
			ip := strings.TrimSpace(parts[0])
			if ip != "" {
				return ip
			}
		}
	}
	xr := strings.TrimSpace(r.Header.Get("X-Real-IP"))
	if xr != "" {
		return xr
	}
	host := r.RemoteAddr
	if i := strings.LastIndex(host, ":"); i > 0 {
		host = host[:i]
	}
	return strings.Trim(host, "[]")
}
