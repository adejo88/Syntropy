// Package customeraccounts owns customer authentication, browser sessions and
// account-only operations. Operator identities and CRM phone matches never
// cross this interface as customer authentication.
package customeraccounts

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/auditlog"
	"github.com/salanium/syntropy/services/api/internal/customeraccess"
	"github.com/salanium/syntropy/services/api/internal/fleet"
)

var (
	errCredentials     = errors.New("Phone or password is incorrect")
	errPassword        = errors.New("Use 15–128 characters and avoid common or repeated passwords")
	errUnavailable     = errors.New("Account registration is unavailable at this hotspot")
	errConflict        = errors.New("Unable to create this account. Sign in or contact hotspot support")
	errLimited         = errors.New("Too many attempts. Please try again later")
	errReauth          = errors.New("Confirm your current password before continuing")
	errActionRequired  = errors.New("Active plans or pending purchases must be resolved before closing your account")
	errHotspotNotFound = errors.New("This hotspot is not available")
)

type Service struct {
	pool  *pgxpool.Pool
	slots chan struct{}
	dummy string
}

func NewService(pool *pgxpool.Pool) *Service {
	dummy, err := hashPassword("unusable dummy account password")
	if err != nil {
		panic(err)
	}
	return &Service{pool: pool, slots: make(chan struct{}, 4), dummy: dummy}
}
func (s *Service) acquire(ctx context.Context) error {
	select {
	case s.slots <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	default:
		return errLimited
	}
}
func (s *Service) release() { <-s.slots }
func (s *Service) limit(ctx context.Context, org uuid.UUID, key string, max int) error {
	var count int
	err := s.pool.QueryRow(ctx, `INSERT INTO portal_rate_counters(org_id,counter_key,window_start,count)
 VALUES($1,$2,date_bin('15 minutes',now(),'2000-01-01'::timestamptz),1)
 ON CONFLICT(org_id,counter_key,window_start) DO UPDATE SET count=portal_rate_counters.count+1 RETURNING count`, org, key).Scan(&count)
	if err != nil {
		return err
	}
	if count > max {
		return errLimited
	}
	return nil
}
func (s *Service) router(ctx context.Context, slug string) (uuid.UUID, uuid.UUID, string, error) {
	org, id, canonical, err := s.routerBySlug(ctx, slug)
	if errors.Is(err, pgx.ErrNoRows) && slug == fleet.LegacyCaptiveSlug {
		var n int
		var only string
		qerr := s.pool.QueryRow(ctx, `
			SELECT count(*), COALESCE(min(r.portal_slug), '')
			FROM routers r JOIN organizations o ON o.id = r.org_id
			WHERE r.status <> 'disabled' AND o.status = 'active'
		`).Scan(&n, &only)
		if qerr != nil {
			return uuid.Nil, uuid.Nil, "", qerr
		}
		if next, ok := fleet.SoleRouterSlug(slug, false, n, only); ok {
			org, id, canonical, err = s.routerBySlug(ctx, next)
		}
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, uuid.Nil, "", errHotspotNotFound
	}
	return org, id, canonical, err
}
func (s *Service) routerBySlug(ctx context.Context, slug string) (uuid.UUID, uuid.UUID, string, error) {
	var org, id uuid.UUID
	var canonical string
	err := s.pool.QueryRow(ctx, `SELECT r.org_id, r.id, r.portal_slug FROM routers r JOIN organizations o ON o.id=r.org_id WHERE r.portal_slug=$1 AND r.status<>'disabled' AND o.status='active'`, slug).Scan(&org, &id, &canonical)
	return org, id, canonical, err
}
func (s *Service) settings(ctx context.Context, org uuid.UUID) (bool, bool, error) {
	var register, buy bool
	err := s.pool.QueryRow(ctx, `SELECT registration_enabled,purchases_enabled FROM customer_account_settings WHERE org_id=$1`, org).Scan(&register, &buy)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, false, nil
	}
	return register, buy, err
}
func event(ctx context.Context, tx pgx.Tx, p customeraccess.Principal, action string) error {
	return auditlog.Record(ctx, tx, auditlog.Event{OrgID: &p.OrgID, ActorType: "customer", Action: "customer_account." + action, EntityType: "customer_account", EntityID: &p.AccountID, Metadata: map[string]any{"customer_account_id": p.AccountID.String()}})
}
func (s *Service) authenticate(ctx context.Context, org uuid.UUID, phone, pw, device, ip string, register bool) (string, customeraccess.Principal, error) {
	var p customeraccess.Principal
	p.OrgID = org
	phone = normalizePhone(phone)
	if phone == "" {
		return "", p, errCredentials
	}
	key, err := s.rateKey(ctx, org)
	if err != nil {
		return "", p, err
	}
	if err := s.limit(ctx, org, keyedCounter(key, "customer-auth-ip", ip), 120); err != nil {
		return "", p, err
	}
	if err := s.limit(ctx, org, keyedCounter(key, "customer-auth-phone", phone), 5); err != nil {
		return "", p, err
	}
	if err := s.acquire(ctx); err != nil {
		return "", p, err
	}
	defer s.release()
	var encoded, status string
	if register {
		enabled, _, err := s.settings(ctx, org)
		if err != nil {
			return "", p, err
		}
		if !enabled {
			return "", p, errUnavailable
		}
		encoded, err = hashPassword(pw)
		if err != nil {
			return "", p, err
		}
	} else {
		err := s.pool.QueryRow(ctx, `SELECT id,password_hash,status FROM customer_accounts WHERE org_id=$1 AND phone=$2`, org, phone).Scan(&p.AccountID, &encoded, &status)
		if errors.Is(err, pgx.ErrNoRows) {
			encoded = s.dummy
		} else if err != nil {
			return "", p, err
		}
		if !verifyPassword(pw, encoded) || status != "active" {
			auditlog.RecordStandalone(ctx, s.pool, auditlog.Event{OrgID: &org, ActorType: auditlog.ActorSystem, Action: "customer_account.login", Outcome: auditlog.OutcomeDenied, Reason: "INVALID_CREDENTIALS"})
			return "", p, errCredentials
		}
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", p, err
	}
	defer tx.Rollback(ctx)
	if register {
		err = tx.QueryRow(ctx, `INSERT INTO customer_accounts(org_id,phone,password_hash) VALUES($1,$2,$3) RETURNING id`, org, phone, encoded).Scan(&p.AccountID)
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == "23505" {
			return "", p, errConflict
		}
		if err != nil {
			return "", p, err
		}
	} else {
		var current string
		err = tx.QueryRow(ctx, `SELECT password_hash FROM customer_accounts WHERE org_id=$1 AND id=$2 AND status='active' FOR UPDATE`, org, p.AccountID).Scan(&current)
		if err != nil || current != encoded {
			return "", p, errCredentials
		}
	}
	raw, err := token()
	if err != nil {
		return "", p, err
	}
	if len(device) > 200 {
		device = device[:200]
	}
	err = tx.QueryRow(ctx, `INSERT INTO customer_account_sessions(org_id,account_id,token_hash,device_label) VALUES($1,$2,$3,$4) RETURNING id`, org, p.AccountID, digest(raw), device).Scan(&p.SessionID)
	if err != nil {
		return "", p, err
	}
	_, err = tx.Exec(ctx, `UPDATE customer_account_sessions SET revoked_at=now() WHERE org_id=$1 AND account_id=$2 AND revoked_at IS NULL AND id IN (
 SELECT id FROM customer_account_sessions WHERE org_id=$1 AND account_id=$2 AND revoked_at IS NULL ORDER BY created_at DESC,id DESC OFFSET 5)`, org, p.AccountID)
	if err != nil {
		return "", p, err
	}
	action := "login"
	if register {
		action = "register"
	}
	if err = event(ctx, tx, p, action); err != nil {
		return "", p, err
	}
	// Only failures consume the account budget. The IP budget counts every
	// attempt to bound registration and password-hashing work across accounts.
	if _, err = tx.Exec(ctx, `UPDATE portal_rate_counters SET count=GREATEST(0,count-1) WHERE org_id=$1 AND counter_key=$2 AND window_start=date_bin('15 minutes',now(),'2000-01-01'::timestamptz)`, org, keyedCounter(key, "customer-auth-phone", phone)); err != nil {
		return "", p, err
	}
	return raw, p, tx.Commit(ctx)
}
func (s *Service) session(ctx context.Context, raw string) (customeraccess.Principal, error) {
	var p customeraccess.Principal
	if len(raw) != 43 {
		return p, errCredentials
	}
	err := s.pool.QueryRow(ctx, `UPDATE customer_account_sessions s SET last_seen_at=now() FROM customer_accounts a
 WHERE s.token_hash=$1 AND s.revoked_at IS NULL AND s.expires_at>now() AND s.last_seen_at>now()-interval '7 days'
 AND a.id=s.account_id AND a.org_id=s.org_id AND a.status='active' RETURNING s.org_id,s.account_id,s.id`, digest(raw)).Scan(&p.OrgID, &p.AccountID, &p.SessionID)
	return p, err
}
func (s *Service) secureChange(ctx context.Context, p customeraccess.Principal, action, current, next string, target uuid.UUID) error {
	var verified, replacement string
	if action == "password" || action == "reauth" {
		if err := s.limit(ctx, p.OrgID, "customer-password:"+p.AccountID.String(), 5); err != nil {
			return err
		}
		if err := s.acquire(ctx); err != nil {
			return err
		}
		defer s.release()
		if err := s.pool.QueryRow(ctx, `SELECT password_hash FROM customer_accounts WHERE id=$1 AND org_id=$2 AND status='active'`, p.AccountID, p.OrgID).Scan(&verified); err != nil {
			return errCredentials
		}
		if !verifyPassword(current, verified) {
			return errCredentials
		}
		if action == "password" {
			var err error
			replacement, err = hashPassword(next)
			if err != nil {
				return err
			}
		}
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var encoded string
	if err = tx.QueryRow(ctx, `SELECT password_hash FROM customer_accounts WHERE id=$1 AND org_id=$2 AND status='active' FOR UPDATE`, p.AccountID, p.OrgID).Scan(&encoded); err != nil {
		return errCredentials
	}
	if verified != "" && encoded != verified {
		return errCredentials
	}
	if action == "close" {
		var fresh bool
		if err = tx.QueryRow(ctx, `SELECT authenticated_at>now()-interval '5 minutes' FROM customer_account_sessions WHERE id=$1 AND revoked_at IS NULL`, p.SessionID).Scan(&fresh); err != nil || !fresh {
			return errReauth
		}
	}
	switch action {
	case "reauth":
		_, err = tx.Exec(ctx, `UPDATE customer_account_sessions SET authenticated_at=now() WHERE id=$1 AND revoked_at IS NULL`, p.SessionID)
	case "password":
		_, err = tx.Exec(ctx, `UPDATE customer_accounts SET password_hash=$2,updated_at=now() WHERE id=$1`, p.AccountID, replacement)
		if err == nil {
			_, err = tx.Exec(ctx, `UPDATE customer_account_sessions SET revoked_at=now() WHERE account_id=$1 AND revoked_at IS NULL`, p.AccountID)
		}
		if err == nil {
			_, err = tx.Exec(ctx, `UPDATE customer_account_recoveries SET consumed_at=now() WHERE account_id=$1 AND consumed_at IS NULL`, p.AccountID)
		}
	case "logout", "logout_all", "revoke_session":
		if action == "logout" {
			target = p.SessionID
		}
		_, err = tx.Exec(ctx, `UPDATE customer_account_sessions SET revoked_at=now() WHERE org_id=$1 AND account_id=$2 AND revoked_at IS NULL AND ($3::uuid IS NULL OR id=$3)`, p.OrgID, p.AccountID, nullableID(target))
	case "close":
		var busy bool
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM entitlements WHERE customer_account_id=$1 AND status IN ('active','grace','pending_fulfillment') AND expires_at>now()) OR EXISTS(SELECT 1 FROM payment_intents WHERE customer_account_id=$1 AND status NOT IN ('fulfilled','refunded') AND NOT(status='expired' AND created_at<now()-interval '30 days' AND NOT EXISTS(SELECT 1 FROM payments p WHERE p.intent_id=payment_intents.id)))`, p.AccountID).Scan(&busy)
		if err != nil {
			return err
		}
		if busy {
			return errActionRequired
		}
		_, err = tx.Exec(ctx, `UPDATE customer_accounts SET status='closed',phone=NULL,password_hash='',updated_at=now() WHERE id=$1`, p.AccountID)
		if err == nil {
			_, err = tx.Exec(ctx, `UPDATE customer_account_sessions SET revoked_at=now() WHERE account_id=$1 AND revoked_at IS NULL`, p.AccountID)
		}
	default:
		return errors.New("unsupported account action")
	}
	if err != nil {
		return err
	}
	if err = event(ctx, tx, p, action); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
func nullableID(id uuid.UUID) any {
	if id == uuid.Nil {
		return nil
	}
	return id
}

// PurchaseOwner validates the tenant and current rollout gate inside checkout.
func PurchaseOwner(ctx context.Context, pool customeraccess.Querier, org uuid.UUID) (any, error) {
	owner, err := customeraccess.Owner(ctx, org)
	if err != nil || owner == nil {
		return owner, err
	}
	var enabled bool
	err = pool.QueryRow(ctx, `SELECT purchases_enabled FROM customer_account_settings WHERE org_id=$1`, org).Scan(&enabled)
	if err != nil || !enabled {
		return nil, errUnavailable
	}
	return owner, nil
}

// IntentOwned fails closed for communications: a DB error must not cause a
// message containing account purchase details to an unverified contact.
func IntentOwned(ctx context.Context, db customeraccess.Querier, id uuid.UUID) bool {
	var owned bool
	err := db.QueryRow(ctx, `SELECT customer_account_id IS NOT NULL FROM payment_intents WHERE id=$1`, id).Scan(&owned)
	return err != nil || owned
}

// RecordAction makes account-owned commerce mutations fail atomically if their
// customer audit event cannot be recorded. Anonymous callers are unchanged.
func RecordAction(ctx context.Context, tx pgx.Tx, action, entity string, id uuid.UUID) error {
	p, ok := customeraccess.From(ctx)
	if !ok {
		return nil
	}
	return auditlog.Record(ctx, tx, auditlog.Event{OrgID: &p.OrgID, ActorType: "customer", Action: "customer_account." + action, EntityType: entity, EntityID: &id, Metadata: map[string]any{"customer_account_id": p.AccountID.String()}})
}

func keyedCounter(key []byte, purpose, value string) string {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(purpose + ":" + value))
	return fmt.Sprintf("%s:%x", purpose, h.Sum(nil))
}
func (s *Service) rateKey(ctx context.Context, org uuid.UUID) ([]byte, error) {
	var key []byte
	err := s.pool.QueryRow(ctx, `SELECT rate_limit_key FROM customer_account_settings WHERE org_id=$1`, org).Scan(&key)
	if errors.Is(err, pgx.ErrNoRows) {
		_, err = s.pool.Exec(ctx, `INSERT INTO customer_account_settings(org_id) VALUES($1) ON CONFLICT DO NOTHING`, org)
		if err == nil {
			err = s.pool.QueryRow(ctx, `SELECT rate_limit_key FROM customer_account_settings WHERE org_id=$1`, org).Scan(&key)
		}
	}
	return key, err
}
