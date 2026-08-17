package radiusops

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Service exposes org-scoped FreeRADIUS operational tables (never cross-tenant).
type Service struct {
	pool *pgxpool.Pool
}

// NewService constructs radiusops Service.
func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

// CheckRow is a radcheck row with password redacted.
type CheckRow struct {
	ID            int64      `json:"id"`
	Username      string     `json:"username"`
	DisplayName   string     `json:"display_name"`
	Attribute     string     `json:"attribute"`
	Op            string     `json:"op"`
	ValuePreview  string     `json:"value_preview"` // never full password
	Sensitive     bool       `json:"sensitive"`
	EntitlementID *uuid.UUID `json:"entitlement_id,omitempty"`
	PackageName   string     `json:"package_name,omitempty"`
	Phone         *string    `json:"phone,omitempty"`
	Status        string     `json:"entitlement_status,omitempty"`
}

// AcctRow is a radacct session row.
type AcctRow struct {
	RadAcctID        int64      `json:"radacctid"`
	Username         string     `json:"username"`
	DisplayName      string     `json:"display_name"`
	AcctSessionID    string     `json:"acct_session_id"`
	NasIPAddress     string     `json:"nas_ip_address"`
	FramedIP         *string    `json:"framed_ip,omitempty"`
	CallingStationID *string    `json:"calling_station_id,omitempty"`
	AcctStartTime    *time.Time `json:"acct_start_time,omitempty"`
	AcctStopTime     *time.Time `json:"acct_stop_time,omitempty"`
	AcctSessionTime  *int64     `json:"acct_session_time,omitempty"`
	AcctInputOctets  *int64     `json:"acct_input_octets,omitempty"`
	AcctOutputOctets *int64     `json:"acct_output_octets,omitempty"`
	TotalOctets      int64      `json:"total_octets"`
	Online           bool       `json:"online"`
	EntitlementID    *uuid.UUID `json:"entitlement_id,omitempty"`
	PackageName      string     `json:"package_name,omitempty"`
	Phone            *string    `json:"phone,omitempty"`
	RouterName       *string    `json:"router_name,omitempty"`
}

// ListRadcheck returns org AAA credentials metadata (passwords never returned).
func (s *Service) ListRadcheck(ctx context.Context, orgID uuid.UUID, limit int) ([]CheckRow, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.pool.Query(ctx, `
		SELECT rc.id, rc.username, rc.attribute, rc.op, rc.value,
		       e.id, e.phone, e.status, e.package_snapshot->>'name'
		FROM radcheck rc
		JOIN session_bindings sb ON sb.radius_username = rc.username
		JOIN entitlements e ON e.id = sb.entitlement_id AND e.org_id = $1
		ORDER BY rc.id DESC
		LIMIT $2
	`, orgID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CheckRow
	for rows.Next() {
		var r CheckRow
		var raw string
		var pkg *string
		if err := rows.Scan(&r.ID, &r.Username, &r.Attribute, &r.Op, &raw,
			&r.EntitlementID, &r.Phone, &r.Status, &pkg); err != nil {
			return nil, err
		}
		if pkg != nil {
			r.PackageName = *pkg
		}
		r.Sensitive = strings.Contains(strings.ToLower(r.Attribute), "password")
		if r.Sensitive {
			r.ValuePreview = "••••••••"
		} else if len(raw) > 48 {
			r.ValuePreview = raw[:48] + "…"
		} else {
			r.ValuePreview = raw
		}
		r.DisplayName = label(r.Phone, r.PackageName, r.Username)
		out = append(out, r)
	}
	return out, rows.Err()
}

// ListRadacct returns org accounting sessions (live first when activeOnly).
func (s *Service) ListRadacct(ctx context.Context, orgID uuid.UUID, activeOnly bool, limit int) ([]AcctRow, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	q := `
		SELECT ra.radacctid, ra.username, COALESCE(ra.acctsessionid,''),
		       COALESCE(ra.nasipaddress::text,''), ra.framedipaddress::text,
		       NULLIF(ra.callingstationid,''), ra.acctstarttime, ra.acctstoptime,
		       ra.acctsessiontime, ra.acctinputoctets, ra.acctoutputoctets,
		       e.id, e.phone, e.package_snapshot->>'name', r.name
		FROM radacct ra
		JOIN session_bindings sb ON sb.radius_username = ra.username
		JOIN entitlements e ON e.id = sb.entitlement_id AND e.org_id = $1
		LEFT JOIN routers r ON r.id = COALESCE(sb.nas_id, e.router_id)
		WHERE 1=1`
	if activeOnly {
		q += ` AND ra.acctstoptime IS NULL`
	}
	q += ` ORDER BY ra.acctstarttime DESC NULLS LAST LIMIT $2`

	rows, err := s.pool.Query(ctx, q, orgID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AcctRow
	for rows.Next() {
		var a AcctRow
		var framed, calling, pkg, rname *string
		if err := rows.Scan(
			&a.RadAcctID, &a.Username, &a.AcctSessionID, &a.NasIPAddress, &framed,
			&calling, &a.AcctStartTime, &a.AcctStopTime, &a.AcctSessionTime,
			&a.AcctInputOctets, &a.AcctOutputOctets,
			&a.EntitlementID, &a.Phone, &pkg, &rname,
		); err != nil {
			return nil, err
		}
		a.FramedIP = framed
		a.CallingStationID = calling
		a.RouterName = rname
		if pkg != nil {
			a.PackageName = *pkg
		}
		var in, outb int64
		if a.AcctInputOctets != nil {
			in = *a.AcctInputOctets
		}
		if a.AcctOutputOctets != nil {
			outb = *a.AcctOutputOctets
		}
		a.TotalOctets = in + outb
		a.Online = a.AcctStopTime == nil
		a.DisplayName = label(a.Phone, a.PackageName, a.Username)
		out = append(out, a)
	}
	return out, rows.Err()
}

// Overview is live AAA counters from radacct / radcheck / radpostauth / entitlements.
type Overview struct {
	OnlineSessions     int       `json:"online_sessions"`
	ProvisionedUsers   int       `json:"provisioned_users"`
	ActiveEntitlements int       `json:"active_entitlements"`
	Accepts24h         int       `json:"accepts_24h"`
	Rejects24h         int       `json:"rejects_24h"`
	BytesToday         int64     `json:"bytes_today"`
	AsOf               time.Time `json:"as_of"`
}

// LiveOverview counts current RADIUS state for the org.
func (s *Service) LiveOverview(ctx context.Context, orgID uuid.UUID) (Overview, error) {
	var o Overview
	o.AsOf = time.Now().UTC()
	_ = s.pool.QueryRow(ctx, `
		SELECT COUNT(*)::int
		FROM radacct ra
		JOIN session_bindings sb ON sb.radius_username = ra.username
		JOIN entitlements e ON e.id = sb.entitlement_id AND e.org_id = $1
		WHERE ra.acctstoptime IS NULL
	`, orgID).Scan(&o.OnlineSessions)
	// Also count open radacct whose username is currently in this org's radcheck via bindings.
	if o.OnlineSessions == 0 {
		_ = s.pool.QueryRow(ctx, `
			SELECT COUNT(DISTINCT ra.username)::int
			FROM radacct ra
			WHERE ra.acctstoptime IS NULL
			  AND ra.username IN (
			    SELECT sb.radius_username FROM session_bindings sb
			    JOIN entitlements e ON e.id = sb.entitlement_id WHERE e.org_id = $1
			    UNION
			    SELECT e.radius_username FROM entitlements e
			    WHERE e.org_id = $1 AND e.radius_username IS NOT NULL AND e.radius_username <> ''
			  )
		`, orgID).Scan(&o.OnlineSessions)
	}
	_ = s.pool.QueryRow(ctx, `
		SELECT COUNT(DISTINCT rc.username)::int
		FROM radcheck rc
		WHERE rc.attribute = 'Cleartext-Password'
		  AND rc.username IN (
		    SELECT sb.radius_username FROM session_bindings sb
		    JOIN entitlements e ON e.id = sb.entitlement_id WHERE e.org_id = $1
		    UNION
		    SELECT e.radius_username FROM entitlements e
		    WHERE e.org_id = $1 AND e.radius_username IS NOT NULL AND e.radius_username <> ''
		  )
	`, orgID).Scan(&o.ProvisionedUsers)
	_ = s.pool.QueryRow(ctx, `
		SELECT COUNT(*)::int FROM entitlements
		WHERE org_id = $1 AND status IN ('active','grace')
	`, orgID).Scan(&o.ActiveEntitlements)
	_ = s.pool.QueryRow(ctx, `
		SELECT
		  COUNT(*) FILTER (WHERE reply ILIKE '%accept%')::int,
		  COUNT(*) FILTER (WHERE reply ILIKE '%reject%')::int
		FROM radpostauth
		WHERE authdate >= NOW() - interval '24 hours'
		  AND (
		    username IN (
		      SELECT sb.radius_username FROM session_bindings sb
		      JOIN entitlements e ON e.id = sb.entitlement_id WHERE e.org_id = $1
		      UNION
		      SELECT e.radius_username FROM entitlements e
		      WHERE e.org_id = $1 AND e.radius_username IS NOT NULL
		    )
		    OR username = ''
		  )
	`, orgID).Scan(&o.Accepts24h, &o.Rejects24h)
	_ = s.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(COALESCE(ra.acctinputoctets,0) + COALESCE(ra.acctoutputoctets,0)), 0)
		FROM radacct ra
		JOIN session_bindings sb ON sb.radius_username = ra.username
		JOIN entitlements e ON e.id = sb.entitlement_id AND e.org_id = $1
		WHERE ra.acctstarttime >= date_trunc('day', NOW())
	`, orgID).Scan(&o.BytesToday)
	return o, nil
}

func label(phone *string, pkg, username string) string {
	if phone != nil && *phone != "" {
		return *phone
	}
	if pkg != "" {
		return pkg + " · " + shortUser(username)
	}
	return shortUser(username)
}

func shortUser(u string) string {
	if strings.HasPrefix(u, "e_") && len(u) > 10 {
		return "Guest-" + u[2:10]
	}
	if strings.HasPrefix(u, "p_") && len(u) > 10 {
		return "PPPoE-" + u[2:10]
	}
	if len(u) > 16 {
		return u[:16] + "…"
	}
	return u
}
