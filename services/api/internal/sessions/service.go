package sessions

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/auditlog"
	"github.com/salanium/syntropy/services/api/internal/auth"
)

var (
	ErrNotFound      = errors.New("not found")
	ErrForbidden     = errors.New("forbidden")
	ErrInvalidCursor = errors.New("invalid session cursor")
)

// LiveSession is one RouterOS accounting session. A commercial entitlement can
// have several live sessions; fields describing usage totals are entitlement-
// wide, while octets and accounting timestamps describe this network session.
type LiveSession struct {
	EntitlementID       uuid.UUID  `json:"entitlement_id"`
	NetworkSessionID    string     `json:"network_session_id,omitempty"`
	RadiusUsername      string     `json:"radius_username"`
	DisplayName         string     `json:"display_name"`
	PackageName         string     `json:"package_name,omitempty"`
	MacAddress          *string    `json:"mac_address,omitempty"`
	FramedIP            *string    `json:"framed_ip,omitempty"`
	NasIdentifier       *string    `json:"nas_identifier,omitempty"`
	AcctSessionID       *string    `json:"acct_session_id,omitempty"`
	Phone               *string    `json:"phone,omitempty"`
	ServiceType         string     `json:"service_type"`
	Source              string     `json:"source,omitempty"`
	Status              string     `json:"status"`
	NetworkState        string     `json:"network_state"`
	AccountingFreshness string     `json:"accounting_freshness"`
	ExpiresAt           time.Time  `json:"expires_at"`
	BytesUsed           int64      `json:"bytes_used"`
	BytesLimit          *int64     `json:"bytes_limit,omitempty"`
	RouterName          *string    `json:"router_name,omitempty"`
	SiteName            *string    `json:"site_name,omitempty"`
	SiteID              *uuid.UUID `json:"site_id,omitempty"`
	SessionTimeSec      *int64     `json:"session_time_sec,omitempty"`
	// InputOctets is RADIUS Acct-Input-Octets: octets the access point received from the device (upload).
	InputOctets *int64 `json:"input_octets,omitempty"`
	// OutputOctets is RADIUS Acct-Output-Octets: octets the access point sent to the device (download).
	OutputOctets     *int64     `json:"output_octets,omitempty"`
	TotalOctets      int64      `json:"total_octets"`
	Online           bool       `json:"online"`
	AcctStartTime    *time.Time `json:"acct_start_time,omitempty"`
	LastAccountingAt *time.Time `json:"last_accounting_at,omitempty"`
	UsageAsOf        *time.Time `json:"usage_as_of,omitempty"`
	UsageFreshness   string     `json:"usage_freshness"`
	VoucherCode      *string    `json:"voucher_code,omitempty"`
}

type ListFilter struct {
	Limit  int
	Cursor string
}

type Summary struct {
	OnlineSessions     int `json:"online_sessions"`
	OpenSessions       int `json:"open_sessions"`
	ActiveEntitlements int `json:"active_entitlements"`
	StaleOpenSessions  int `json:"stale_open_sessions"`
	UsageMismatches    int `json:"usage_mismatches"`
}

type ListResult struct {
	Items      []LiveSession `json:"items"`
	Summary    Summary       `json:"summary"`
	NextCursor string        `json:"next_cursor,omitempty"`
}

// Service lists sessions and enqueues CoA disconnects.
type Service struct {
	pool       *pgxpool.Pool
	freshAfter time.Duration
}

// NewService constructs sessions Service.
func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, freshAfter: 150 * time.Second}
}

// WithFreshAfter sets the live-session accounting window.
func (s *Service) WithFreshAfter(d time.Duration) *Service {
	if d > 0 {
		s.freshAfter = d
	}
	return s
}

func (s *Service) freshSQL() string {
	d := s.freshAfter
	if d <= 0 {
		d = 150 * time.Second
	}
	return fmt.Sprintf("make_interval(secs => %d)", int(d.Seconds()))
}

type cursor struct {
	ExpiresAt   time.Time `json:"expires_at"`
	Entitlement uuid.UUID `json:"entitlement"`
	Session     string    `json:"session"`
}

// ListActive returns one row per open accounting session, plus valid
// entitlements without an open session. Online requires both an open row and a
// recent accounting observation; an old open row is delayed, not proof of life.
func (s *Service) ListActive(ctx context.Context, orgID uuid.UUID, filter ListFilter) (ListResult, error) {
	if filter.Limit <= 0 {
		filter.Limit = 200
	}
	if filter.Limit > 500 {
		filter.Limit = 500
	}
	args := []any{orgID}
	where := `WHERE e.org_id = $1 AND e.status IN ('active', 'grace', 'pending_fulfillment')`
	if filter.Cursor != "" {
		c, err := decodeCursor(filter.Cursor)
		if err != nil {
			return ListResult{}, err
		}
		args = append(args, c.ExpiresAt, c.Entitlement, c.Session)
		where += ` AND (e.expires_at, e.id, COALESCE(ra.acctuniqueid, '')) > ($2, $3, $4)`
	}
	args = append(args, filter.Limit+1)
	limitArg := len(args)
	rows, err := s.pool.Query(ctx, `
		SELECT
			e.id, COALESCE(ra.acctuniqueid, ''),
			COALESCE(sb.radius_username, COALESCE(e.radius_username, e.pppoe_username, '')),
			e.package_snapshot->>'name',
			COALESCE(ra.callingstationid, sb.mac_address::text),
			COALESCE(host(ra.framedipaddress), host(sb.framed_ip)),
			COALESCE(ra_router.nas_identifier, sb.nas_identifier),
			COALESCE(ra.acctsessionid, sb.acct_session_id),
			e.phone, e.service_type, e.source, e.status, e.expires_at,
			e.bytes_closed + COALESCE(open_usage.input_octets, 0) + COALESCE(open_usage.output_octets, 0),
			e.bytes_limit, r.name, si.name, si.id,
			ra.acctsessiontime, ra.acctinputoctets, ra.acctoutputoctets,
			(ra.radacctid IS NOT NULL AND COALESCE(ra.acctupdatetime, ra.acctstarttime) > NOW() - `+s.freshSQL()+`) AS online,
			ra.acctstarttime, COALESCE(ra.acctupdatetime, ra.acctstarttime),
			GREATEST(open_usage.last_observed_at, final_usage.last_observed_at),
			`+voucherHintSelect+`
		FROM entitlements e
		LEFT JOIN session_bindings sb ON sb.entitlement_id = e.id
		LEFT JOIN radacct ra ON ra.username = COALESCE(sb.radius_username, COALESCE(e.radius_username, e.pppoe_username, ''))
			AND ra.acctstoptime IS NULL
		LEFT JOIN routers ra_router ON ra_router.org_id = e.org_id AND host(ra_router.wg_allowed_ip) = host(ra.nasipaddress)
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
		`+where+`
		ORDER BY e.expires_at, e.id, COALESCE(ra.acctuniqueid, '')
		LIMIT $`+itoa(limitArg), args...)
	if err != nil {
		return ListResult{}, err
	}
	defer rows.Close()

	out := ListResult{Items: make([]LiveSession, 0, filter.Limit)}
	for rows.Next() {
		var ls LiveSession
		var online, open bool
		var pkg, networkSession *string
		var lastAccounting *time.Time
		if err := rows.Scan(
			&ls.EntitlementID, &networkSession, &ls.RadiusUsername, &pkg,
			&ls.MacAddress, &ls.FramedIP, &ls.NasIdentifier, &ls.AcctSessionID,
			&ls.Phone, &ls.ServiceType, &ls.Source, &ls.Status, &ls.ExpiresAt,
			&ls.BytesUsed, &ls.BytesLimit, &ls.RouterName, &ls.SiteName, &ls.SiteID,
			&ls.SessionTimeSec, &ls.InputOctets, &ls.OutputOctets,
			&online, &ls.AcctStartTime, &lastAccounting, &ls.UsageAsOf, &ls.VoucherCode,
		); err != nil {
			return ListResult{}, err
		}
		if pkg != nil {
			ls.PackageName = *pkg
		}
		if networkSession != nil {
			ls.NetworkSessionID = *networkSession
		}
		open = ls.NetworkSessionID != ""
		ls.Online = online
		ls.LastAccountingAt = lastAccounting
		switch {
		case online:
			ls.NetworkState = "online"
			ls.AccountingFreshness = "fresh"
			ls.UsageFreshness = "live"
		case open:
			ls.NetworkState = "accounting_delayed"
			ls.AccountingFreshness = "delayed"
			ls.UsageFreshness = "delayed"
		default:
			ls.NetworkState = "plan_active"
			ls.AccountingFreshness = "unknown"
			ls.UsageFreshness = "unavailable"
			if ls.UsageAsOf != nil {
				ls.UsageFreshness = "final"
			}
		}
		if ls.InputOctets != nil {
			ls.TotalOctets += *ls.InputOctets
		}
		if ls.OutputOctets != nil {
			ls.TotalOctets += *ls.OutputOctets
		}
		if !open {
			ls.TotalOctets = ls.BytesUsed
		}
		ls.DisplayName = sessionDisplay(ls)
		out.Items = append(out.Items, ls)
	}
	if err := rows.Err(); err != nil {
		return ListResult{}, err
	}
	if len(out.Items) > filter.Limit {
		last := out.Items[filter.Limit-1]
		out.NextCursor = encodeCursor(cursor{ExpiresAt: last.ExpiresAt, Entitlement: last.EntitlementID, Session: last.NetworkSessionID})
		out.Items = out.Items[:filter.Limit]
	}
	if err := s.pool.QueryRow(ctx, `
		SELECT
			COUNT(*) FILTER (WHERE ra.radacctid IS NOT NULL AND COALESCE(ra.acctupdatetime, ra.acctstarttime) > NOW() - `+s.freshSQL()+`),
			COUNT(ra.radacctid), COUNT(DISTINCT e.id),
			COUNT(*) FILTER (WHERE ra.radacctid IS NOT NULL AND COALESCE(ra.acctupdatetime, ra.acctstarttime) <= NOW() - `+s.freshSQL()+`)
		FROM entitlements e
		LEFT JOIN session_bindings sb ON sb.entitlement_id = e.id
		LEFT JOIN radacct ra ON ra.username = COALESCE(sb.radius_username, COALESCE(e.radius_username, e.pppoe_username, ''))
			AND ra.acctstoptime IS NULL
		WHERE e.org_id = $1 AND e.status IN ('active', 'grace', 'pending_fulfillment')
	`, orgID).Scan(&out.Summary.OnlineSessions, &out.Summary.OpenSessions, &out.Summary.ActiveEntitlements, &out.Summary.StaleOpenSessions); err != nil {
		return ListResult{}, err
	}
	if err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM entitlements e
		LEFT JOIN LATERAL (
			SELECT SUM(COALESCE(acctinputoctets,0)+COALESCE(acctoutputoctets,0))::bigint AS octets
			FROM radacct WHERE username=e.radius_username AND acctstoptime IS NULL
		) live ON true
		WHERE e.org_id=$1 AND e.status='active'
		  AND e.bytes_used IS DISTINCT FROM e.bytes_closed + COALESCE(live.octets,0)
	`, orgID).Scan(&out.Summary.UsageMismatches); err != nil {
		return ListResult{}, err
	}
	return out, nil
}

func encodeCursor(c cursor) string {
	b, _ := json.Marshal(c)
	return base64.RawURLEncoding.EncodeToString(b)
}

func decodeCursor(raw string) (cursor, error) {
	var c cursor
	b, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil || json.Unmarshal(b, &c) != nil || c.ExpiresAt.IsZero() || c.Entitlement == uuid.Nil {
		return cursor{}, ErrInvalidCursor
	}
	return c, nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [12]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

// voucherHintSelect is the masked code an operator can recognise. The full
// code is not stored in clear text after it is issued.
const voucherHintSelect = `(SELECT NULLIF(btrim(v.code_hint), '')
 FROM vouchers v
 WHERE v.org_id = e.org_id
   AND (v.redeemed_entitlement_id = e.id OR (e.source = 'voucher' AND e.source_id = v.id))
 ORDER BY (v.redeemed_entitlement_id = e.id) DESC, v.redeemed_at DESC NULLS LAST
 LIMIT 1)`

func sessionDisplay(ls LiveSession) string {
	if ls.Phone != nil && *ls.Phone != "" {
		return *ls.Phone
	}
	if u := strings.TrimSpace(ls.RadiusUsername); u != "" && !strings.HasPrefix(u, "e_") && !strings.HasPrefix(u, "p_") {
		return u
	}
	if ls.PackageName != "" {
		return ls.PackageName + " · " + friendlyUser(ls.RadiusUsername)
	}
	return friendlyUser(ls.RadiusUsername)
}

func friendlyUser(u string) string {
	u = strings.TrimSpace(u)
	if u == "" {
		return "Guest"
	}
	if strings.HasPrefix(u, "e_") && len(u) > 10 {
		return "Guest-" + u[2:10]
	}
	if strings.HasPrefix(u, "p_") && len(u) > 10 {
		return "PPPoE-" + u[2:10]
	}
	if len(u) > 18 {
		return u[:18] + "…"
	}
	return u
}

// Kick enqueues CoA disconnect. Paid entitlement stays active (use Revoke to cancel).
func (s *Service) Kick(ctx context.Context, orgID, entitlementID, actor uuid.UUID, role auth.Role, reason string) error {
	return s.KickSession(ctx, orgID, entitlementID, "", actor, role, reason)
}

// KickSession targets one accounting session when acctUniqueID is supplied.
func (s *Service) KickSession(ctx context.Context, orgID, entitlementID uuid.UUID, acctUniqueID string, actor uuid.UUID, role auth.Role, reason string) error {
	if !auth.CanWriteOrg(role) {
		return ErrForbidden
	}
	if reason == "" {
		reason = "admin_coa_kick"
	}

	var status string
	err := s.pool.QueryRow(ctx, `
		SELECT status FROM entitlements WHERE id = $1 AND org_id = $2
	`, entitlementID, orgID).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if acctUniqueID != "" {
		var found bool
		err := s.pool.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM radacct ra JOIN entitlements e ON e.radius_username = ra.username
				WHERE e.id = $1 AND e.org_id = $2 AND ra.acctuniqueid = $3 AND ra.acctstoptime IS NULL
			)
		`, entitlementID, orgID, acctUniqueID).Scan(&found)
		if err != nil {
			return err
		}
		if !found {
			return ErrNotFound
		}
	}

	payload, _ := json.Marshal(map[string]any{
		"entitlement_id":       entitlementID.String(),
		"reason":               reason,
		"acct_unique_id":       acctUniqueID,
		"preserve_entitlement": true,
	})

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	_, err = tx.Exec(ctx, `
		INSERT INTO outbox (org_id, aggregate_type, aggregate_id, event_type, payload)
		VALUES ($1, 'entitlement', $2, 'coa_disconnect', $3)
	`, orgID, entitlementID, payload)
	if err != nil {
		return err
	}

	if err := auditlog.Record(ctx, tx, auditlog.Event{
		OrgID:       &orgID,
		ActorUserID: &actor,
		Action:      "session.kick",
		EntityType:  "entitlement",
		EntityID:    &entitlementID,
		Metadata: map[string]any{
			"reason":         reason,
			"acct_unique_id": acctUniqueID,
		},
	}); err != nil {
		return err
	}

	return tx.Commit(ctx)
}
