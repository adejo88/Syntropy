package local

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/identity"
)

// Sessions stores the Syntropy organization chosen for an Authula session.
// The Authula token does not carry that organization.
type Sessions struct {
	pool *pgxpool.Pool
}

// NewSessions binds the store to the application pool.
func NewSessions(pool *pgxpool.Pool) *Sessions {
	return &Sessions{pool: pool}
}

// Save records the organization, role, and platform flag for one Authula session.
func (s *Sessions) Save(ctx context.Context, row identity.StaffSession) error {
	if s == nil || s.pool == nil {
		return identity.ErrProviderUnavailable
	}
	row.SessionID = strings.TrimSpace(row.SessionID)
	if row.SessionID == "" || row.UserID == uuid.Nil || row.OrgID == uuid.Nil {
		return identity.ErrProviderUnavailable
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO identity_sessions (session_id, user_id, org_id, role, plat)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (session_id) DO UPDATE
		SET user_id = EXCLUDED.user_id,
		    org_id = EXCLUDED.org_id,
		    role = EXCLUDED.role,
		    plat = EXCLUDED.plat`,
		row.SessionID, row.UserID, row.OrgID, row.Role, row.Plat)
	if unavailable(err) {
		return identity.ErrProviderUnavailable
	}
	return err
}

// Load returns the live role for the organization stored with the session.
// A missing or inactive membership is ErrInvalidCredentials.
//
// org_members and organizations are protected by row-level security on
// syntropy.org_id. That setting is empty while the access token is still
// being checked, so the join runs in a transaction that sets the
// organization from identity_sessions first. The setting is local to the
// transaction and is discarded on rollback.
func (s *Sessions) Load(ctx context.Context, sessionID string) (identity.StaffSession, error) {
	if s == nil || s.pool == nil {
		return identity.StaffSession{}, identity.ErrProviderUnavailable
	}
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return identity.StaffSession{}, identity.ErrInvalidCredentials
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return identity.StaffSession{}, sessionErr(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var orgID uuid.UUID
	err = tx.QueryRow(ctx, `
		SELECT org_id FROM identity_sessions WHERE session_id = $1`, sessionID).Scan(&orgID)
	if errors.Is(err, pgx.ErrNoRows) {
		return identity.StaffSession{}, identity.ErrInvalidCredentials
	}
	if err != nil {
		return identity.StaffSession{}, sessionErr(err)
	}
	if _, err = tx.Exec(ctx, `SELECT set_config('syntropy.org_id', $1, true)`, orgID.String()); err != nil {
		return identity.StaffSession{}, sessionErr(err)
	}

	var row identity.StaffSession
	err = tx.QueryRow(ctx, `
		SELECT s.session_id, s.user_id, s.org_id, om.role::text, (s.plat AND u.is_platform_admin)
		FROM identity_sessions s
		JOIN users u ON u.id = s.user_id
		JOIN org_members om ON om.user_id = s.user_id AND om.org_id = s.org_id
		JOIN organizations o ON o.id = s.org_id
		WHERE s.session_id = $1
		  AND u.status = 'active'
		  AND om.status = 'active'
		  AND o.status = 'active'`, sessionID).Scan(
		&row.SessionID, &row.UserID, &row.OrgID, &row.Role, &row.Plat)
	if errors.Is(err, pgx.ErrNoRows) {
		return identity.StaffSession{}, identity.ErrInvalidCredentials
	}
	if err != nil {
		return identity.StaffSession{}, sessionErr(err)
	}
	return row, nil
}

// Delete removes one session row. A missing row succeeds.
func (s *Sessions) Delete(ctx context.Context, sessionID string) error {
	if s == nil || s.pool == nil {
		return identity.ErrProviderUnavailable
	}
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return nil
	}
	_, err := s.pool.Exec(ctx, `DELETE FROM identity_sessions WHERE session_id = $1`, sessionID)
	return sessionErr(err)
}

// DeleteUser removes every session for the person.
func (s *Sessions) DeleteUser(ctx context.Context, userID uuid.UUID) error {
	var pool *pgxpool.Pool
	if s != nil {
		pool = s.pool
	}
	db, err := dbOrPool(ctx, pool)
	if err != nil {
		return err
	}
	if userID == uuid.Nil {
		return nil
	}
	_, err = db.Exec(ctx, `DELETE FROM identity_sessions WHERE user_id = $1`, userID)
	return sessionErr(err)
}

// DeleteOrg removes sessions bound to one organization.
func (s *Sessions) DeleteOrg(ctx context.Context, userID, orgID uuid.UUID) error {
	if s == nil || s.pool == nil {
		return identity.ErrProviderUnavailable
	}
	_, err := s.pool.Exec(ctx, `
		DELETE FROM identity_sessions WHERE user_id = $1 AND org_id = $2`, userID, orgID)
	return sessionErr(err)
}

// SessionIDsForOrg lists Authula session ids bound to one organization.
func (s *Sessions) SessionIDsForOrg(ctx context.Context, userID, orgID uuid.UUID) ([]string, error) {
	if s == nil || s.pool == nil {
		return nil, identity.ErrProviderUnavailable
	}
	rows, err := s.pool.Query(ctx, `
		SELECT session_id FROM identity_sessions WHERE user_id = $1 AND org_id = $2`, userID, orgID)
	if err != nil {
		return nil, sessionErr(err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, sessionErr(err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, sessionErr(err)
	}
	return ids, nil
}

// Rebind moves one existing session to orgID with the live role. Plat stays false.
// A session that is not already stored for this user is ErrInvalidCredentials.
func (s *Sessions) Rebind(ctx context.Context, sessionID string, userID, orgID uuid.UUID, role string) (identity.StaffSession, error) {
	if s == nil || s.pool == nil {
		return identity.StaffSession{}, identity.ErrProviderUnavailable
	}
	sessionID = strings.TrimSpace(sessionID)
	role = strings.TrimSpace(role)
	if sessionID == "" || userID == uuid.Nil || orgID == uuid.Nil || role == "" {
		return identity.StaffSession{}, identity.ErrInvalidCredentials
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE identity_sessions
		SET org_id = $3, role = $4, plat = false
		WHERE session_id = $1 AND user_id = $2`, sessionID, userID, orgID, role)
	if err != nil {
		return identity.StaffSession{}, sessionErr(err)
	}
	if tag.RowsAffected() == 0 {
		return identity.StaffSession{}, identity.ErrInvalidCredentials
	}
	return identity.StaffSession{
		SessionID: sessionID,
		UserID:    userID,
		OrgID:     orgID,
		Role:      role,
		Plat:      false,
	}, nil
}

func sessionErr(err error) error {
	if err == nil {
		return nil
	}
	if unavailable(err) {
		return identity.ErrProviderUnavailable
	}
	return err
}

func unavailable(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, identity.ErrProviderUnavailable) {
		return true
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		code := pgErr.Code
		if strings.HasPrefix(code, "08") || code == "57P01" || code == "57P03" {
			return true
		}
	}
	msg := err.Error()
	return strings.Contains(msg, "connection refused") ||
		strings.Contains(msg, "not currently accepting connections") ||
		strings.Contains(msg, "the database system is shutting down") ||
		strings.Contains(msg, "the database system is starting up")
}
