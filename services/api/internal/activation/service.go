// Package activation implements single-use tenant activation codes: the
// platform admin mints them in the web UI and hands them to new customers, who
// redeem them at /get-started. Redemption runs the same onboard pipeline the
// closed signup form used, so a code-redeemed tenant is byte-identical to a
// provision-admin tenant.
//
// Lifecycle: pending -> claimed -> redeemed, with pending -> voided as an
// operator exit. Claim is a CAS on status; if org creation fails the claim is
// released, but a crash between claim and release leaves the code claimed —
// deliberately fail-closed: an ambiguous code is dead, not double-spendable.
package activation

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/onboard"
)

var (
	// ErrInvalidCode is the generic answer for unknown, mistyped, expired,
	// already-redeemed and voided codes — one message, no enumeration oracle.
	ErrInvalidCode = errors.New("activation: invalid code")
	ErrNotFound    = errors.New("activation: not found")
	ErrInvalidArg  = errors.New("activation: invalid argument")
)

// Mint bounds — a mint is a human pasting codes into chats, not a bulk API.
const (
	MaxMintCount   = 50
	MaxExpiryDays  = 365
	DefaultExpDays = 30
	MaxNoteLength  = 200
)

// Onboarder is the tenant-creation pipeline codes redeem into.
type Onboarder interface {
	CreateOrganization(ctx context.Context, req onboard.CreateRequest) (onboard.CreateResult, error)
}

// Service implements activation code operations.
type Service struct {
	pool    *pgxpool.Pool
	hasher  *Hasher
	onboard Onboarder
}

// NewService constructs an activation Service.
func NewService(pool *pgxpool.Pool, hasher *Hasher, o Onboarder) *Service {
	return &Service{pool: pool, hasher: hasher, onboard: o}
}

// MintRequest is the platform admin's mint payload.
type MintRequest struct {
	Count         int    `json:"count"`
	ExpiresInDays int    `json:"expires_in_days"`
	Note          string `json:"note"`
}

// MintedCode is one freshly minted code. The full code appears here and never
// again — listings and logs carry only Hint.
type MintedCode struct {
	ID        string `json:"id"`
	Code      string `json:"code"`
	ExpiresAt string `json:"expires_at"`
}

// Mint creates Count codes expiring in ExpiresInDays (default 30).
func (s *Service) Mint(ctx context.Context, actorUserID, actorOrgID uuid.UUID, req MintRequest) ([]MintedCode, error) {
	if req.Count < 1 || req.Count > MaxMintCount {
		return nil, ErrInvalidArg
	}
	days := req.ExpiresInDays
	if days == 0 {
		days = DefaultExpDays
	}
	if days < 1 || days > MaxExpiryDays {
		return nil, ErrInvalidArg
	}
	note := strings.TrimSpace(req.Note)
	if len(note) > MaxNoteLength {
		return nil, ErrInvalidArg
	}

	expires := time.Now().UTC().AddDate(0, 0, days)
	out := make([]MintedCode, 0, req.Count)
	for i := 0; i < req.Count; i++ {
		display, err := Generate()
		if err != nil {
			return nil, err
		}
		digest, err := s.hasher.Hash(Normalize(display))
		if err != nil {
			return nil, err
		}
		var id uuid.UUID
		err = s.pool.QueryRow(ctx, `
			INSERT INTO activation_codes (code_hash, code_hint, note, expires_at, created_by)
			VALUES ($1, $2, $3, $4, $5)
			RETURNING id
		`, digest, Hint(display), note, expires, actorUserID).Scan(&id)
		if err != nil {
			return nil, err
		}
		out = append(out, MintedCode{ID: id.String(), Code: display, ExpiresAt: expires.Format(time.RFC3339)})
	}

	_, _ = s.pool.Exec(ctx, `
		INSERT INTO audit_logs (org_id, actor_user_id, actor_type, action, entity_type, metadata)
		VALUES ($1, $2, 'user', 'activation_code.mint', 'activation_code', $3::jsonb)
	`, actorOrgID, actorUserID, mintMeta(req.Count, days))
	return out, nil
}

// CodeRow is a listing entry; the full code is gone the moment Mint returns.
type CodeRow struct {
	ID            string  `json:"id"`
	Hint          string  `json:"code_hint"`
	Note          string  `json:"note"`
	Status        string  `json:"status"`
	ExpiresAt     string  `json:"expires_at"`
	CreatedAt     string  `json:"created_at"`
	RedeemedAt    *string `json:"redeemed_at,omitempty"`
	RedeemedOrg   *string `json:"redeemed_org,omitempty"`
	RedeemedEmail *string `json:"redeemed_email,omitempty"`
	VoidedAt      *string `json:"voided_at,omitempty"`
}

// List returns the most recent codes with redemption details.
func (s *Service) List(ctx context.Context) ([]CodeRow, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT c.id, c.code_hint, c.note, c.status, c.expires_at, c.created_at,
		       c.redeemed_at, o.name, u.email, c.voided_at
		FROM activation_codes c
		LEFT JOIN organizations o ON o.id = c.redeemed_org_id
		LEFT JOIN users u ON u.id = c.redeemed_user_id
		ORDER BY c.created_at DESC
		LIMIT 200
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]CodeRow, 0, 16)
	for rows.Next() {
		var r CodeRow
		var expires, created time.Time
		var redeemedAt, voidedAt *time.Time
		if err := rows.Scan(&r.ID, &r.Hint, &r.Note, &r.Status, &expires, &created,
			&redeemedAt, &r.RedeemedOrg, &r.RedeemedEmail, &voidedAt); err != nil {
			return nil, err
		}
		r.ExpiresAt = expires.Format(time.RFC3339)
		r.CreatedAt = created.Format(time.RFC3339)
		if redeemedAt != nil {
			v := redeemedAt.Format(time.RFC3339)
			r.RedeemedAt = &v
		}
		if voidedAt != nil {
			v := voidedAt.Format(time.RFC3339)
			r.VoidedAt = &v
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Void kills an unused code. Codes already claimed/redeemed/voided are left
// untouched — a claimed code may be mid-org-creation and must not be revived.
func (s *Service) Void(ctx context.Context, actorUserID, actorOrgID, codeID uuid.UUID) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE activation_codes SET status = 'voided', voided_at = NOW(), voided_by = $2
		WHERE id = $1 AND status = 'pending'
	`, codeID, actorUserID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrInvalidCode
	}
	_, _ = s.pool.Exec(ctx, `
		INSERT INTO audit_logs (org_id, actor_user_id, actor_type, action, entity_type, entity_id)
		VALUES ($1, $2, 'user', 'activation_code.void', 'activation_code', $3)
	`, actorOrgID, actorUserID, codeID)
	return nil
}

// CodeInfo is what a customer learns by validating a code before filling the form.
type CodeInfo struct {
	Hint      string `json:"code_hint"`
	Note      string `json:"note"`
	ExpiresAt string `json:"expires_at"`
}

// Validate checks a code without consuming it.
func (s *Service) Validate(ctx context.Context, rawCode string) (CodeInfo, error) {
	code, err := s.lookupLive(ctx, rawCode)
	if err != nil {
		return CodeInfo{}, err
	}
	return CodeInfo{Hint: code.hint, Note: code.note, ExpiresAt: code.expires.Format(time.RFC3339)}, nil
}

// liveCode is the row identity shared by Validate and Redeem.
type liveCode struct {
	id      uuid.UUID
	hint    string
	note    string
	expires time.Time
}

// lookupLive resolves a pending, unexpired code by its hashed form.
func (s *Service) lookupLive(ctx context.Context, rawCode string) (liveCode, error) {
	norm := Normalize(rawCode)
	if norm == "" {
		return liveCode{}, ErrInvalidCode
	}
	digest, err := s.hasher.Hash(norm)
	if err != nil {
		return liveCode{}, ErrInvalidCode
	}
	var c liveCode
	err = s.pool.QueryRow(ctx, `
		SELECT id, code_hint, note, expires_at FROM activation_codes
		WHERE code_hash = $1 AND status = 'pending' AND expires_at > NOW()
	`, digest).Scan(&c.id, &c.hint, &c.note, &c.expires)
	if errors.Is(err, pgx.ErrNoRows) {
		return liveCode{}, ErrInvalidCode
	}
	if err != nil {
		return liveCode{}, err
	}
	return c, nil
}

// Redeem consumes the code and creates the tenant. On org-creation failure the
// code is released back to pending, so a typo'd email does not burn a code.
func (s *Service) Redeem(ctx context.Context, rawCode string, req onboard.CreateRequest) (onboard.CreateResult, error) {
	norm := Normalize(rawCode)
	if norm == "" {
		return onboard.CreateResult{}, ErrInvalidCode
	}
	digest, err := s.hasher.Hash(norm)
	if err != nil {
		return onboard.CreateResult{}, ErrInvalidCode
	}

	// Claim and validate in one CAS statement: status flip is the concurrency
	// boundary, so two concurrent redemptions of the same code resolve to one.
	var code liveCode
	err = s.pool.QueryRow(ctx, `
		UPDATE activation_codes SET status = 'claimed', claimed_at = NOW()
		WHERE code_hash = $1 AND status = 'pending' AND expires_at > NOW()
		RETURNING id, code_hint, note, expires_at
	`, digest).Scan(&code.id, &code.hint, &code.note, &code.expires)
	if errors.Is(err, pgx.ErrNoRows) {
		return onboard.CreateResult{}, ErrInvalidCode
	}
	if err != nil {
		return onboard.CreateResult{}, err
	}

	res, err := s.onboard.CreateOrganization(ctx, req)
	if err != nil {
		if _, rerr := s.pool.Exec(ctx, `
			UPDATE activation_codes SET status = 'pending', claimed_at = NULL
			WHERE id = $1 AND status = 'claimed'
		`, code.id); rerr != nil {
			// release failed: the code stays claimed (fail-closed), which the
			// operator will see as redeemed-pending in listings — acceptable.
			code.note = "release-failed:" + rerr.Error()
		}
		return onboard.CreateResult{}, err
	}

	ctx = auth.WithResolvedOrg(ctx, res.OrgID)

	var ownerID *uuid.UUID
	var uid uuid.UUID
	if err := s.pool.QueryRow(ctx, `
		SELECT user_id FROM org_members WHERE org_id = $1 AND role = 'owner'
		ORDER BY created_at LIMIT 1
	`, res.OrgID).Scan(&uid); err == nil {
		ownerID = &uid
	}

	tag, err := s.pool.Exec(ctx, `
		UPDATE activation_codes SET status = 'redeemed', redeemed_at = NOW(),
		       redeemed_org_id = $2, redeemed_user_id = $3
		WHERE id = $1 AND status = 'claimed'
	`, code.id, res.OrgID, ownerID)
	if err != nil {
		return onboard.CreateResult{}, err
	}
	if tag.RowsAffected() == 0 {
		// Lost a finalize race (should be impossible: claim is held). The org
		// exists and the code stays claimed — fail-closed, operator visible.
		return res, nil
	}

	_, _ = s.pool.Exec(ctx, `
		INSERT INTO audit_logs (org_id, actor_user_id, actor_type, action, entity_type, entity_id, metadata)
		VALUES ($1, NULL, 'system', 'activation_code.redeem', 'activation_code', $2, $3::jsonb)
	`, res.OrgID, code.id, redeemMeta(code.hint))
	return res, nil
}

func mintMeta(count, days int) string {
	b, _ := json.Marshal(map[string]int{"count": count, "expires_in_days": days})
	return string(b)
}

func redeemMeta(hint string) string {
	b, _ := json.Marshal(map[string]string{"code_hint": hint})
	return string(b)
}
