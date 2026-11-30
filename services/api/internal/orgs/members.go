package orgs

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/salanium/syntropy/services/api/internal/auth"
)

const (
	// InviteTokenTTL is how long a member set-password link stays usable.
	InviteTokenTTL = 7 * 24 * time.Hour
	// DefaultMemberPageSize is the members list page size when none is given.
	DefaultMemberPageSize = 20
	maxMemberPageSize     = 100
)

var (
	// ErrPasswordNotAllowed is returned when an invite still includes a password.
	ErrPasswordNotAllowed = errors.New("invitees set their own password")
	// ErrSelfAction is a forbidden change to the caller's own membership.
	ErrSelfAction = errors.New("cannot apply this action to yourself")
	// ErrOwnerTarget is a change to an owner that only transfer-ownership may make.
	ErrOwnerTarget = errors.New("cannot change an owner's membership this way")
	// ErrInviteNotPending is resend or revoke on a membership that is not invited.
	ErrInviteNotPending = errors.New("invite is not pending")
	// ErrNameMismatch is a transfer whose confirmation does not match the org name.
	ErrNameMismatch = errors.New("organization name does not match")
)

// InviteConfig is how member invites are delivered.
type InviteConfig struct {
	AppBase      string
	EmailEnabled bool
}

// WithInvites sets the public app origin and whether Resend is configured.
func (s *Service) WithInvites(cfg InviteConfig) *Service {
	s.appBase = strings.TrimRight(strings.TrimSpace(cfg.AppBase), "/")
	s.emailEnabled = cfg.EmailEnabled
	return s
}

// Member is an org membership row, including pending invites.
type Member struct {
	ID          uuid.UUID  `json:"id"`
	UserID      uuid.UUID  `json:"user_id"`
	Email       string     `json:"email"`
	DisplayName *string    `json:"display_name,omitempty"`
	Role        auth.Role  `json:"role"`
	Status      string     `json:"status"`
	InvitedAt   *time.Time `json:"invited_at,omitempty"`
	JoinedAt    *time.Time `json:"joined_at,omitempty"`
	LastLoginAt *time.Time `json:"last_login_at,omitempty"`
}

// MemberList is a page of members.
type MemberList struct {
	Items []Member `json:"items"`
	Total int      `json:"total"`
	Page  int      `json:"page"`
	Limit int      `json:"limit"`
}

// MemberQuery filters and pages the members list.
type MemberQuery struct {
	Q      string
	Role   string
	Status string
	Page   int
	Limit  int
}

// InviteResult is the create/resend response. InviteURL is set only when
// mail is off, and only on this response (Cache-Control: no-store).
type InviteResult struct {
	Member    Member     `json:"member"`
	Delivery  string     `json:"delivery"`
	InviteURL string     `json:"invite_url,omitempty"`
	EmailID   *uuid.UUID `json:"email_id,omitempty"`
}

// ListMembersPage lists members with server-side filters and pagination.
func (s *Service) ListMembersPage(ctx context.Context, orgID uuid.UUID, q MemberQuery) (MemberList, error) {
	page, limit := q.Page, q.Limit
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = DefaultMemberPageSize
	}
	if limit > maxMemberPageSize {
		limit = maxMemberPageSize
	}
	search := escapeLike(strings.TrimSpace(q.Q))
	var roleFilter *string
	if r, ok := parseListedRole(q.Role); ok {
		v := string(r)
		roleFilter = &v
	} else if strings.TrimSpace(q.Role) != "" {
		return MemberList{}, fmt.Errorf("%w: role must be owner, admin, cashier, or viewer", ErrInvalidInput)
	}
	var statusFilter *string
	switch st := strings.TrimSpace(q.Status); st {
	case "", "all":
	case "active", "invited", "disabled":
		statusFilter = &st
	default:
		return MemberList{}, fmt.Errorf("%w: status must be active, invited, or disabled", ErrInvalidInput)
	}

	var total int
	if err := s.pool.QueryRow(ctx, `
		SELECT count(*) FROM org_members m
		JOIN users u ON u.id = m.user_id
		WHERE m.org_id = $1
		  AND ($2 = '' OR u.email ILIKE '%' || $2 || '%' ESCAPE '\' OR COALESCE(u.display_name, '') ILIKE '%' || $2 || '%' ESCAPE '\' OR m.role::text ILIKE '%' || $2 || '%' ESCAPE '\')
		  AND ($3::text IS NULL OR m.role::text = $3)
		  AND ($4::text IS NULL OR m.status = $4)
	`, orgID, search, roleFilter, statusFilter).Scan(&total); err != nil {
		return MemberList{}, err
	}
	offset := (page - 1) * limit
	rows, err := s.pool.Query(ctx, `
		SELECT m.id, m.user_id, u.email, u.display_name, m.role, m.status, m.invited_at, m.joined_at, u.last_login_at
		FROM org_members m
		JOIN users u ON u.id = m.user_id
		WHERE m.org_id = $1
		  AND ($2 = '' OR u.email ILIKE '%' || $2 || '%' ESCAPE '\' OR COALESCE(u.display_name, '') ILIKE '%' || $2 || '%' ESCAPE '\' OR m.role::text ILIKE '%' || $2 || '%' ESCAPE '\')
		  AND ($3::text IS NULL OR m.role::text = $3)
		  AND ($4::text IS NULL OR m.status = $4)
		ORDER BY
			CASE m.status WHEN 'invited' THEN 0 WHEN 'active' THEN 1 ELSE 2 END,
			m.created_at
		LIMIT $5 OFFSET $6
	`, orgID, search, roleFilter, statusFilter, limit, offset)
	if err != nil {
		return MemberList{}, err
	}
	defer rows.Close()
	items := []Member{}
	for rows.Next() {
		var m Member
		if err := rows.Scan(&m.ID, &m.UserID, &m.Email, &m.DisplayName, &m.Role, &m.Status, &m.InvitedAt, &m.JoinedAt, &m.LastLoginAt); err != nil {
			return MemberList{}, err
		}
		items = append(items, m)
	}
	if err := rows.Err(); err != nil {
		return MemberList{}, err
	}
	return MemberList{Items: items, Total: total, Page: page, Limit: limit}, nil
}

// ListMembers lists every member (used by older callers). Prefer ListMembersPage.
func (s *Service) ListMembers(ctx context.Context, orgID uuid.UUID) ([]Member, error) {
	list, err := s.ListMembersPage(ctx, orgID, MemberQuery{Page: 1, Limit: maxMemberPageSize})
	if err != nil {
		return nil, err
	}
	return list.Items, nil
}

// loadActor returns the caller's live membership role. Authorization must
// use the database, not the JWT, so a role change (including an ownership
// transfer) takes effect on the next request even if the access token is
// still the previous role.
func loadActor(ctx context.Context, tx pgx.Tx, orgID, actor uuid.UUID) (auth.Role, error) {
	var role auth.Role
	var status string
	err := tx.QueryRow(ctx, `
		SELECT role, status FROM org_members
		WHERE org_id = $1 AND user_id = $2
		FOR UPDATE
	`, orgID, actor).Scan(&role, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrForbidden
	}
	if err != nil {
		return "", err
	}
	if status != "active" {
		return "", ErrForbidden
	}
	return role, nil
}

// InviteMember adds a colleague by email. The inviter never chooses a password.
// A new account gets a one-time set-password link. An existing account is
// added as an active member and keeps its current password.
func (s *Service) InviteMember(ctx context.Context, orgID, actor uuid.UUID, actorRole auth.Role, email string, memberRole auth.Role, password string) (InviteResult, error) {
	if strings.TrimSpace(password) != "" {
		return InviteResult{}, ErrPasswordNotAllowed
	}
	email = strings.ToLower(strings.TrimSpace(email))
	if !validInviteEmail(email) {
		return InviteResult{}, fmt.Errorf("%w: enter a valid email address", ErrInvalidInput)
	}
	if _, ok := auth.ParseInviteRole(string(memberRole)); !ok {
		return InviteResult{}, fmt.Errorf("%w: role must be admin, cashier, or viewer", ErrInvalidInput)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return InviteResult{}, err
	}
	defer tx.Rollback(ctx)

	actorLive, err := loadActor(ctx, tx, orgID, actor)
	if err != nil {
		return InviteResult{}, err
	}
	if !auth.CanManageMembers(actorLive) {
		return InviteResult{}, ErrForbidden
	}

	var (
		userID     uuid.UUID
		userStatus string
		hasSetup   bool
	)
	err = tx.QueryRow(ctx, `
		SELECT id, status, setup_token_hash IS NOT NULL FROM users WHERE email = $1
	`, email).Scan(&userID, &userStatus, &hasSetup)
	newUser := false
	if errors.Is(err, pgx.ErrNoRows) {
		newUser = true
		discard, herr := discardPasswordHash()
		if herr != nil {
			return InviteResult{}, herr
		}
		if err := tx.QueryRow(ctx, `
			INSERT INTO users (email, password_hash, status) VALUES ($1, $2, 'active') RETURNING id
		`, email, discard).Scan(&userID); err != nil {
			return InviteResult{}, err
		}
		userStatus = "active"
		hasSetup = false
	} else if err != nil {
		return InviteResult{}, err
	}
	if userStatus != "active" {
		return InviteResult{}, fmt.Errorf("%w: that account is disabled", ErrInvalidInput)
	}

	// Existing membership?
	var existingID uuid.UUID
	var existingStatus string
	err = tx.QueryRow(ctx, `SELECT id, status FROM org_members WHERE org_id = $1 AND user_id = $2`, orgID, userID).Scan(&existingID, &existingStatus)
	if err == nil {
		return InviteResult{}, ErrConflict
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return InviteResult{}, err
	}

	needsLink := newUser || hasSetup
	status := "active"
	if needsLink {
		status = "invited"
	}
	var m Member
	err = tx.QueryRow(ctx, `
		INSERT INTO org_members (org_id, user_id, role, status, invited_at, joined_at)
		VALUES ($1, $2, $3, $4, NOW(), CASE WHEN $4 = 'active' THEN NOW() ELSE NULL END)
		RETURNING id, user_id, role, status, invited_at, joined_at
	`, orgID, userID, memberRole, status).Scan(&m.ID, &m.UserID, &m.Role, &m.Status, &m.InvitedAt, &m.JoinedAt)
	if err != nil {
		if isUniqueViolation(err) {
			return InviteResult{}, ErrConflict
		}
		return InviteResult{}, err
	}
	m.Email = email

	out := InviteResult{Member: m, Delivery: "existing_account"}
	if needsLink {
		raw, hash, terr := newInviteToken()
		if terr != nil {
			return InviteResult{}, terr
		}
		expires := time.Now().UTC().Add(InviteTokenTTL)
		if _, err := tx.Exec(ctx, `
			UPDATE users SET setup_token_hash = $2, setup_token_expires_at = $3, updated_at = NOW()
			WHERE id = $1
		`, userID, hash, expires); err != nil {
			return InviteResult{}, err
		}
		link := s.inviteLink(raw)
		if s.emailEnabled && link != "" {
			var orgName string
			_ = tx.QueryRow(ctx, `SELECT name FROM organizations WHERE id = $1`, orgID).Scan(&orgName)
			subject := "You're invited to " + strings.TrimSpace(orgName) + " on Syntropy"
			if strings.TrimSpace(orgName) == "" {
				subject = "You're invited to a Syntropy organization"
			}
			body := memberInviteBody(orgName, link)
			var mailID uuid.UUID
			if err := tx.QueryRow(ctx, `
				SELECT syntropy_queue_member_invite($1, $2, $3, $4, $5, $6)
			`, orgID, actor, userID, email, subject, body).Scan(&mailID); err != nil {
				return InviteResult{}, err
			}
			out.Delivery = "email"
			out.EmailID = &mailID
		} else {
			out.Delivery = "console_link"
			out.InviteURL = link
		}
	}

	_, _ = tx.Exec(ctx, `
		INSERT INTO audit_logs (org_id, actor_user_id, actor_type, action, entity_type, entity_id, metadata)
		VALUES ($1, $2, 'user', 'member.invite', 'org_member', $3, jsonb_build_object('email', $4::text, 'role', $5::text, 'delivery', $6::text))
	`, orgID, actor, m.ID, email, string(memberRole), out.Delivery)
	if err := tx.Commit(ctx); err != nil {
		return InviteResult{}, err
	}
	return out, nil
}

// ResendInvite issues a new set-password link for a pending invite.
func (s *Service) ResendInvite(ctx context.Context, orgID, actor uuid.UUID, actorRole auth.Role, memberID uuid.UUID) (InviteResult, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return InviteResult{}, err
	}
	defer tx.Rollback(ctx)

	actorLive, err := loadActor(ctx, tx, orgID, actor)
	if err != nil {
		return InviteResult{}, err
	}
	if !auth.CanManageMembers(actorLive) {
		return InviteResult{}, ErrForbidden
	}

	var m Member
	err = tx.QueryRow(ctx, `
		SELECT m.id, m.user_id, u.email, u.display_name, m.role, m.status, m.invited_at, m.joined_at, u.last_login_at
		FROM org_members m JOIN users u ON u.id = m.user_id
		WHERE m.id = $1 AND m.org_id = $2
		FOR UPDATE OF m
	`, memberID, orgID).Scan(&m.ID, &m.UserID, &m.Email, &m.DisplayName, &m.Role, &m.Status, &m.InvitedAt, &m.JoinedAt, &m.LastLoginAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return InviteResult{}, ErrNotFound
	}
	if err != nil {
		return InviteResult{}, err
	}
	if m.Status != "invited" {
		return InviteResult{}, ErrInviteNotPending
	}
	raw, hash, err := newInviteToken()
	if err != nil {
		return InviteResult{}, err
	}
	expires := time.Now().UTC().Add(InviteTokenTTL)
	if _, err := tx.Exec(ctx, `
		UPDATE users SET setup_token_hash = $2, setup_token_expires_at = $3, updated_at = NOW()
		WHERE id = $1
	`, m.UserID, hash, expires); err != nil {
		return InviteResult{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE org_members SET invited_at = NOW() WHERE id = $1`, m.ID); err != nil {
		return InviteResult{}, err
	}
	now := time.Now().UTC()
	m.InvitedAt = &now
	link := s.inviteLink(raw)
	out := InviteResult{Member: m, Delivery: "console_link", InviteURL: link}
	if s.emailEnabled && link != "" {
		var orgName string
		_ = tx.QueryRow(ctx, `SELECT name FROM organizations WHERE id = $1`, orgID).Scan(&orgName)
		subject := "Your Syntropy invitation"
		body := memberInviteBody(orgName, link)
		var mailID uuid.UUID
		if err := tx.QueryRow(ctx, `
			SELECT syntropy_queue_member_invite($1, $2, $3, $4, $5, $6)
		`, orgID, actor, m.UserID, m.Email, subject, body).Scan(&mailID); err != nil {
			return InviteResult{}, err
		}
		out.Delivery = "email"
		out.EmailID = &mailID
		out.InviteURL = ""
	}
	_, _ = tx.Exec(ctx, `
		INSERT INTO audit_logs (org_id, actor_user_id, actor_type, action, entity_type, entity_id, metadata)
		VALUES ($1, $2, 'user', 'member.invite_resend', 'org_member', $3, jsonb_build_object('delivery', $4::text))
	`, orgID, actor, m.ID, out.Delivery)
	if err := tx.Commit(ctx); err != nil {
		return InviteResult{}, err
	}
	return out, nil
}

// UpdateMember changes a member's role and/or membership status.
func (s *Service) UpdateMember(ctx context.Context, orgID, actor uuid.UUID, actorRole auth.Role, memberID uuid.UUID, newRole *auth.Role, newStatus *string) (Member, error) {
	if newRole == nil && newStatus == nil {
		return Member{}, fmt.Errorf("%w: provide a role or a status", ErrInvalidInput)
	}
	if newRole != nil {
		if _, ok := auth.ParseInviteRole(string(*newRole)); !ok {
			return Member{}, fmt.Errorf("%w: role must be admin, cashier, or viewer", ErrInvalidInput)
		}
	}
	if newStatus != nil {
		switch *newStatus {
		case "active", "disabled":
		default:
			return Member{}, fmt.Errorf("%w: status must be active or disabled", ErrInvalidInput)
		}
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Member{}, err
	}
	defer tx.Rollback(ctx)

	actorLive, err := loadActor(ctx, tx, orgID, actor)
	if err != nil {
		return Member{}, err
	}
	if !auth.CanManageMembers(actorLive) {
		return Member{}, ErrForbidden
	}

	var m Member
	err = tx.QueryRow(ctx, `
		SELECT m.id, m.user_id, u.email, u.display_name, m.role, m.status, m.invited_at, m.joined_at, u.last_login_at
		FROM org_members m JOIN users u ON u.id = m.user_id
		WHERE m.id = $1 AND m.org_id = $2
		FOR UPDATE OF m
	`, memberID, orgID).Scan(&m.ID, &m.UserID, &m.Email, &m.DisplayName, &m.Role, &m.Status, &m.InvitedAt, &m.JoinedAt, &m.LastLoginAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Member{}, ErrNotFound
	}
	if err != nil {
		return Member{}, err
	}
	if m.UserID == actor && newStatus != nil && *newStatus == "disabled" {
		return Member{}, ErrSelfAction
	}
	if m.Role == auth.RoleOwner {
		return Member{}, ErrOwnerTarget
	}
	if m.Status == "invited" && newStatus != nil && *newStatus == "disabled" {
		return Member{}, fmt.Errorf("%w: revoke a pending invite instead of disabling it", ErrInvalidInput)
	}

	role := m.Role
	if newRole != nil {
		role = *newRole
	}
	status := m.Status
	if newStatus != nil {
		status = *newStatus
	}
	err = tx.QueryRow(ctx, `
		UPDATE org_members SET role = $2, status = $3 WHERE id = $1
		RETURNING id, user_id, role, status, invited_at, joined_at
	`, m.ID, role, status).Scan(&m.ID, &m.UserID, &m.Role, &m.Status, &m.InvitedAt, &m.JoinedAt)
	if err != nil {
		return Member{}, err
	}
	if status == "disabled" {
		if _, err := tx.Exec(ctx, `
			UPDATE refresh_tokens SET revoked_at = NOW()
			WHERE user_id = $1 AND org_id = $2 AND revoked_at IS NULL
		`, m.UserID, orgID); err != nil {
			return Member{}, err
		}
	}
	_, _ = tx.Exec(ctx, `
		INSERT INTO audit_logs (org_id, actor_user_id, actor_type, action, entity_type, entity_id, metadata)
		VALUES ($1, $2, 'user', 'member.update', 'org_member', $3, jsonb_build_object('role', $4::text, 'status', $5::text))
	`, orgID, actor, m.ID, string(m.Role), m.Status)
	if err := tx.Commit(ctx); err != nil {
		return Member{}, err
	}
	return m, nil
}

// RemoveMember removes a membership. The last owner cannot be removed.
func (s *Service) RemoveMember(ctx context.Context, orgID, actor uuid.UUID, actorRole auth.Role, memberID uuid.UUID) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	actorLive, err := loadActor(ctx, tx, orgID, actor)
	if err != nil {
		return err
	}
	if !auth.CanManageMembers(actorLive) {
		return ErrForbidden
	}

	var userID uuid.UUID
	var role auth.Role
	var status string
	err = tx.QueryRow(ctx, `
		SELECT user_id, role, status FROM org_members WHERE id = $1 AND org_id = $2 FOR UPDATE
	`, memberID, orgID).Scan(&userID, &role, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if role == auth.RoleOwner {
		var owners int
		if err := tx.QueryRow(ctx, `
			SELECT count(*) FROM org_members
			WHERE org_id = $1 AND role = 'owner' AND status = 'active'
		`, orgID).Scan(&owners); err != nil {
			return err
		}
		if owners <= 1 {
			return ErrLastOwner
		}
		if actorRole != auth.RoleOwner {
			return ErrOwnerTarget
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM org_members WHERE id = $1 AND org_id = $2`, memberID, orgID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE refresh_tokens SET revoked_at = NOW()
		WHERE user_id = $1 AND org_id = $2 AND revoked_at IS NULL
	`, userID, orgID); err != nil {
		return err
	}
	_, _ = tx.Exec(ctx, `
		INSERT INTO audit_logs (org_id, actor_user_id, actor_type, action, entity_type, entity_id, metadata)
		VALUES ($1, $2, 'user', 'member.remove', 'org_member', $3, jsonb_build_object('removed_user_id', $4::uuid, 'was_status', $5::text))
	`, orgID, actor, memberID, userID, status)
	return tx.Commit(ctx)
}

// TransferOwnership makes target the sole owner. Previous owners become admin.
// Only the current owner may call this, and they must type the organization name.
func (s *Service) TransferOwnership(ctx context.Context, orgID, actor uuid.UUID, actorRole auth.Role, targetUser uuid.UUID, confirmName string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	actorLive, err := loadActor(ctx, tx, orgID, actor)
	if err != nil {
		return err
	}
	if actorLive != auth.RoleOwner {
		return ErrForbidden
	}
	if targetUser == actor {
		return fmt.Errorf("%w: you are already the owner", ErrInvalidInput)
	}

	var name string
	err = tx.QueryRow(ctx, `SELECT name FROM organizations WHERE id = $1 FOR UPDATE`, orgID).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if strings.TrimSpace(confirmName) != name {
		return ErrNameMismatch
	}
	var targetRole auth.Role
	var targetStatus, userStatus string
	err = tx.QueryRow(ctx, `
		SELECT m.role, m.status, u.status
		FROM org_members m JOIN users u ON u.id = m.user_id
		WHERE m.org_id = $1 AND m.user_id = $2
		FOR UPDATE OF m
	`, orgID, targetUser).Scan(&targetRole, &targetStatus, &userStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if targetStatus != "active" || userStatus != "active" {
		return fmt.Errorf("%w: the new owner must be an active member", ErrInvalidInput)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE org_members SET role = 'admin'
		WHERE org_id = $1 AND role = 'owner' AND user_id <> $2
	`, orgID, targetUser); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE org_members SET role = 'owner' WHERE org_id = $1 AND user_id = $2
	`, orgID, targetUser); err != nil {
		return err
	}
	_, _ = tx.Exec(ctx, `
		INSERT INTO audit_logs (org_id, actor_user_id, actor_type, action, entity_type, entity_id, metadata)
		VALUES ($1, $2, 'user', 'member.owner_transfer', 'organization', $1, jsonb_build_object('to', $3::uuid))
	`, orgID, actor, targetUser)
	return tx.Commit(ctx)
}

func (s *Service) inviteLink(raw string) string {
	base := s.appBase
	if base == "" {
		return ""
	}
	return base + "/set-password?t=" + raw
}

func newInviteToken() (raw string, hash []byte, err error) {
	b := make([]byte, 32)
	if _, err = rand.Read(b); err != nil {
		return "", nil, err
	}
	raw = base64.RawURLEncoding.EncodeToString(b)
	sum := sha256.Sum256([]byte(raw))
	return raw, sum[:], nil
}

func discardPasswordHash() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return auth.HashPassword(base64.RawURLEncoding.EncodeToString(b))
}

func escapeLike(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `%`, `\%`)
	s = strings.ReplaceAll(s, `_`, `\_`)
	return s
}

func validInviteEmail(email string) bool {
	if len(email) < 5 || len(email) > 254 || strings.ContainsAny(email, " \t\r\n") {
		return false
	}
	at := strings.LastIndex(email, "@")
	if at < 1 || at == len(email)-1 {
		return false
	}
	return strings.Contains(email[at+1:], ".")
}

func parseListedRole(raw string) (auth.Role, bool) {
	switch r := auth.Role(strings.TrimSpace(raw)); r {
	case auth.RoleOwner, auth.RoleAdmin, auth.RoleCashier, auth.RoleViewer:
		return r, true
	default:
		return "", false
	}
}

func memberInviteBody(orgName, link string) string {
	name := strings.TrimSpace(orgName)
	if name == "" {
		name = "a Syntropy organization"
	}
	return "You have been invited to " + name + " on Syntropy.\n\n" +
		"Set your own password using this one-time link (valid for 7 days):\n" +
		link + "\n\nIf you did not expect this invitation, you can ignore this email."
}
