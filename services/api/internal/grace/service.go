package grace

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/auditlog"
	"github.com/salanium/syntropy/services/api/internal/customeraccess"
	"github.com/salanium/syntropy/services/api/internal/radiuswriter"
)

var (
	ErrNotFound     = errors.New("not found")
	ErrInvalidInput = errors.New("invalid input")
	ErrRateLimited  = errors.New("rate limited")
	ErrNotAllowed   = errors.New("grace not allowed")
)

// Service manages bank-transfer grace clocks.
type Service struct {
	pool  *pgxpool.Pool
	clock func() time.Time
}

// NewService constructs grace Service.
func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, clock: time.Now}
}

// WithClock injects a clock (tests).
func (s *Service) WithClock(fn func() time.Time) *Service {
	s.clock = fn
	return s
}

type policy struct {
	Enabled                   bool   `json:"enabled"`
	MaxDurationSec            int    `json:"max_duration_sec"`
	GraceGrantsPerMACPerHour  int    `json:"grace_grants_per_mac_per_hour"`
	GraceGrantsPerIPPerHour   int    `json:"grace_grants_per_ip_per_hour"`
	GraceGrantsPerPhonePerDay int    `json:"grace_grants_per_phone_per_day"`
	GraceRateLimit            string `json:"grace_rate_limit"`
}

func applyPolicyDefaults(p policy) policy {
	// Default off — unpaid access is opt-in per org.
	if p.MaxDurationSec <= 0 {
		p.MaxDurationSec = 300
	}
	if p.GraceGrantsPerMACPerHour <= 0 {
		p.GraceGrantsPerMACPerHour = 3
	}
	if p.GraceGrantsPerIPPerHour <= 0 {
		p.GraceGrantsPerIPPerHour = 5
	}
	if p.GraceGrantsPerPhonePerDay <= 0 {
		p.GraceGrantsPerPhonePerDay = 10
	}
	if strings.TrimSpace(p.GraceRateLimit) == "" {
		p.GraceRateLimit = "256k/256k"
	}
	return p
}

// GraceIdentityOK requires a MAC or a server-observed IP (never a client-forged empty body).
func GraceIdentityOK(mac, ip string) bool {
	return strings.TrimSpace(mac) != "" || strings.TrimSpace(ip) != ""
}

// NormalizeGraceMAC rejects a non-empty value that is not a MAC address.
// An empty MAC is allowed when the server observed an IP.
func NormalizeGraceMAC(mac string) (string, error) {
	mac = strings.TrimSpace(mac)
	if mac == "" {
		return "", nil
	}
	norm := radiuswriter.NormalizeMAC(mac)
	if norm == "" {
		return "", ErrInvalidInput
	}
	return norm, nil
}

// StartGrace activates short unpaid access after intent (bank transfer).
func (s *Service) StartGrace(ctx context.Context, intentID uuid.UUID, mac, ip, phone string) (expiresAt time.Time, err error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return time.Time{}, err
	}
	defer tx.Rollback(ctx)
	if err := customeraccess.Check(ctx, tx, "intent", intentID); err != nil {
		return time.Time{}, err
	}

	var (
		orgID  uuid.UUID
		status string
		gpRaw  json.RawMessage
	)
	err = tx.QueryRow(ctx, `
		SELECT pi.org_id, pi.status, o.grace_policy
		FROM payment_intents pi
		JOIN organizations o ON o.id = pi.org_id
		WHERE pi.id = $1
		FOR UPDATE OF pi
	`, intentID).Scan(&orgID, &status, &gpRaw)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, ErrNotFound
	}
	if err != nil {
		return time.Time{}, err
	}
	if status != "awaiting_customer_payment" && status != "checkout_opened" && status != "created" {
		return time.Time{}, ErrNotAllowed
	}

	var p policy
	_ = json.Unmarshal(gpRaw, &p)
	p = applyPolicyDefaults(p)
	if !p.Enabled {
		return time.Time{}, ErrNotAllowed
	}
	if !GraceIdentityOK(mac, ip) {
		return time.Time{}, ErrInvalidInput
	}

	now := s.clock().UTC()
	if mac != "" {
		norm, err := NormalizeGraceMAC(mac)
		if err != nil {
			return time.Time{}, err
		}
		mac = norm
		var n int
		if err := tx.QueryRow(ctx, `
			SELECT COUNT(*) FROM grace_grants
			WHERE org_id = $1 AND mac_address = $2::macaddr AND granted_at > $3
		`, orgID, mac, now.Add(-time.Hour)).Scan(&n); err != nil {
			return time.Time{}, err
		}
		if n >= p.GraceGrantsPerMACPerHour {
			return time.Time{}, ErrRateLimited
		}
	}
	if ip != "" {
		var n int
		if err := tx.QueryRow(ctx, `
			SELECT COUNT(*) FROM grace_grants
			WHERE org_id = $1 AND client_ip = $2::inet AND granted_at > $3
		`, orgID, ip, now.Add(-time.Hour)).Scan(&n); err != nil {
			return time.Time{}, err
		}
		if n >= p.GraceGrantsPerIPPerHour {
			return time.Time{}, ErrRateLimited
		}
	}
	if phone != "" {
		var n int
		if err := tx.QueryRow(ctx, `
			SELECT COUNT(*) FROM grace_grants
			WHERE org_id = $1 AND phone = $2 AND granted_at > $3
		`, orgID, phone, now.Add(-24*time.Hour)).Scan(&n); err != nil {
			return time.Time{}, err
		}
		if n >= p.GraceGrantsPerPhonePerDay {
			return time.Time{}, ErrRateLimited
		}
	}

	exp := now.Add(time.Duration(p.MaxDurationSec) * time.Second)
	tag, err := tx.Exec(ctx, `
		UPDATE payment_intents SET
			status = 'grace_active',
			grace_access_until = $2,
			grace_consumed = true,
			updated_at = NOW()
		WHERE id = $1 AND COALESCE(grace_consumed, false) = false
	`, intentID, exp)
	if err != nil {
		return time.Time{}, err
	}
	if tag.RowsAffected() == 0 {
		return time.Time{}, ErrNotAllowed
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO grace_grants (org_id, intent_id, mac_address, client_ip, phone, granted_at, expires_at)
		VALUES ($1,$2,NULLIF($3,'')::macaddr,NULLIF($4,'')::inet,NULLIF($5,''),$6,$7)
	`, orgID, intentID, mac, ip, phone, now, exp)
	if err != nil {
		// mac cast may fail — retry without mac
		_, err = tx.Exec(ctx, `
			INSERT INTO grace_grants (org_id, intent_id, client_ip, phone, granted_at, expires_at)
			VALUES ($1,$2,NULLIF($3,'')::inet,NULLIF($4,''),$5,$6)
		`, orgID, intentID, ip, phone, now, exp)
		if err != nil {
			return time.Time{}, err
		}
	}

	// Create grace entitlement skeleton for RADIUS provision
	var routerID, siteID uuid.UUID
	var snap json.RawMessage
	_ = tx.QueryRow(ctx, `
		SELECT router_id, package_snapshot FROM payment_intents WHERE id = $1
	`, intentID).Scan(&routerID, &snap)
	_ = tx.QueryRow(ctx, `SELECT site_id FROM routers WHERE id = $1`, routerID).Scan(&siteID)
	var snapMap map[string]any
	_ = json.Unmarshal(snap, &snapMap)
	if snapMap == nil {
		snapMap = map[string]any{}
	}
	snapMap["rate_limit"] = p.GraceRateLimit
	if capped, err := json.Marshal(snapMap); err == nil {
		snap = capped
	}

	var entID uuid.UUID
	err = tx.QueryRow(ctx, `
		INSERT INTO entitlements (
			org_id, router_id, site_id, service_type, source, source_id, package_snapshot,
			starts_at, expires_at, status, phone, payment_intent_id
		) VALUES (
			$1,$2,$3,'hotspot','grace',$4,$5,$6,$7,'pending_fulfillment',$8,$4
		) RETURNING id
	`, orgID, routerID, siteID, intentID, snap, now, exp, nullStr(phone)).Scan(&entID)
	if err != nil {
		return time.Time{}, err
	}
	payload, _ := json.Marshal(map[string]string{"entitlement_id": entID.String()})
	_, err = tx.Exec(ctx, `
		INSERT INTO outbox (org_id, aggregate_type, aggregate_id, event_type, payload)
		VALUES ($1, 'entitlement', $2, 'provision', $3)
	`, orgID, entID, payload)
	if err != nil {
		return time.Time{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return time.Time{}, err
	}
	return exp, nil
}

// SweepExpired revokes grace intents/entitlements past grace_access_until.
func (s *Service) SweepExpired(ctx context.Context) (int, error) {
	now := s.clock().UTC()
	rows, err := s.pool.Query(ctx, `
		SELECT id, org_id FROM payment_intents
		WHERE status = 'grace_active' AND grace_access_until IS NOT NULL AND grace_access_until < $1
	`, now)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var intentID, orgID uuid.UUID
		if err := rows.Scan(&intentID, &orgID); err != nil {
			return n, err
		}
		_, _ = s.pool.Exec(ctx, `
			UPDATE payment_intents SET status = 'grace_expired', updated_at = NOW() WHERE id = $1
		`, intentID)
		// expire grace entitlements + enqueue revoke
		ents, _ := s.pool.Query(ctx, `
			SELECT id FROM entitlements
			WHERE payment_intent_id = $1 AND source = 'grace' AND status IN ('active','pending_fulfillment','grace')
		`, intentID)
		for ents.Next() {
			var entID uuid.UUID
			_ = ents.Scan(&entID)
			_, _ = s.pool.Exec(ctx, `UPDATE entitlements SET status = 'expired', updated_at = NOW() WHERE id = $1`, entID)
			payload, _ := json.Marshal(map[string]string{"entitlement_id": entID.String(), "reason": "grace_expired"})
			_, _ = s.pool.Exec(ctx, `
				INSERT INTO outbox (org_id, aggregate_type, aggregate_id, event_type, payload)
				VALUES ($1, 'entitlement', $2, 'coa_disconnect', $3)
			`, orgID, entID, payload)
		}
		ents.Close()
		auditlog.RecordStandalone(ctx, s.pool, auditlog.Event{
			OrgID:      &orgID,
			ActorType:  auditlog.ActorSystem,
			Action:     "sweep.grace_expired",
			EntityType: "payment_intent",
			EntityID:   &intentID,
			Metadata:   map[string]any{"reason": "grace_access_until_reached"},
		})
		n++
	}
	return n, rows.Err()
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}
