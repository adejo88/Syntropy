package fleet

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/salanium/syntropy/services/api/internal/auditlog"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/kms"
)

// errRouterAdminMissing means the bootstrap management user is not stored.
// Callers must not invent a new password: that would no longer match the router.
var errRouterAdminMissing = errors.New("router admin credentials unavailable")

// Router admin credential (RB-08): one named management user per router, in a
// full-minus-dangerous-policies group, generated on first bootstrap and
// delivered in the script exactly once. The factory `admin` account is
// disabled afterwards by the auto-hardening push — never during the import,
// which is the one moment a lockout cannot be recovered from.
//
// KMS-wrapped like the ROS API password; plaintext column only when KMS is
// unavailable (lab).
func (s *Service) EnsureRouterAdminCredential(ctx context.Context, orgID, routerID uuid.UUID) (string, string, error) {
	var (
		user    *string
		plain   *string
		ct, dek []byte
		keyID   *string
		ver     *int
	)
	err := s.pool.QueryRow(ctx, `
		SELECT router_admin_user, router_admin_password, router_admin_password_ciphertext,
		       router_admin_password_dek_wrapped, router_admin_password_kms_key_id,
		       router_admin_password_key_version
		FROM routers WHERE id = $1 AND org_id = $2
	`, routerID, orgID).Scan(&user, &plain, &ct, &dek, &keyID, &ver)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", ErrNotFound
	}
	if err != nil {
		return "", "", err
	}
	if user != nil && strings.TrimSpace(*user) != "" {
		if len(ct) > 0 && s.kms != nil {
			if pt, err := s.kms.Decrypt(kms.Envelope{
				Ciphertext: ct, DEKWrapped: dek, KeyID: derefStr(keyID), KeyVersion: derefInt(ver),
			}, kms.AAD(orgID, kms.PurposeRouterAdmin)); err == nil && len(pt) > 0 {
				return strings.TrimSpace(*user), string(pt), nil
			}
		}
		if plain != nil && *plain != "" {
			return strings.TrimSpace(*user), *plain, nil
		}
		// A stored name with no openable password must not be replaced. A new
		// password would no longer match the account on the router.
		return "", "", errRouterAdminMissing
	}
	// Generate: synops-<8 hex of the router UUID>, 18 random bytes — never
	// derived from any public identifier (2026-09-26 audit L3 rule).
	u := "synops-" + routerID.String()[:8]
	b := make([]byte, 18)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	pass := base64.RawURLEncoding.EncodeToString(b)
	if s.kms != nil {
		env, err := s.kms.Encrypt([]byte(pass), kms.AAD(orgID, kms.PurposeRouterAdmin))
		if err != nil {
			return "", "", err
		}
		_, err = s.pool.Exec(ctx, `
			UPDATE routers SET
				router_admin_user = $3,
				router_admin_password = NULL,
				router_admin_password_ciphertext = $4,
				router_admin_password_dek_wrapped = $5,
				router_admin_password_kms_key_id = $6,
				router_admin_password_key_version = $7,
				updated_at = NOW()
			WHERE id = $1 AND org_id = $2
		`, routerID, orgID, u, env.Ciphertext, env.DEKWrapped, env.KeyID, env.KeyVersion)
		return u, pass, err
	}
	_, err = s.pool.Exec(ctx, `
		UPDATE routers SET
			router_admin_user = $3,
			router_admin_password = $4,
			updated_at = NOW()
		WHERE id = $1 AND org_id = $2
	`, routerID, orgID, u, pass)
	return u, pass, err
}

// existingRouterAdmin returns the bootstrap management user already stored for
// this router. It does not generate a replacement. That user is created in
// group full, which includes the sensitive policy /radius add needs.
func (s *Service) existingRouterAdmin(ctx context.Context, orgID, routerID uuid.UUID) (string, string, error) {
	var (
		user    *string
		plain   *string
		ct, dek []byte
		keyID   *string
		ver     *int
	)
	err := s.pool.QueryRow(ctx, `
		SELECT router_admin_user, router_admin_password, router_admin_password_ciphertext,
		       router_admin_password_dek_wrapped, router_admin_password_kms_key_id,
		       router_admin_password_key_version
		FROM routers WHERE id = $1 AND org_id = $2
	`, routerID, orgID).Scan(&user, &plain, &ct, &dek, &keyID, &ver)
	if err != nil {
		return "", "", err
	}
	if user == nil || strings.TrimSpace(*user) == "" {
		return "", "", errRouterAdminMissing
	}
	name := strings.TrimSpace(*user)
	if len(ct) > 0 && s.kms != nil {
		pt, decErr := s.kms.Decrypt(kms.Envelope{
			Ciphertext: ct, DEKWrapped: dek, KeyID: derefStr(keyID), KeyVersion: derefInt(ver),
		}, kms.AAD(orgID, kms.PurposeRouterAdmin))
		if decErr != nil {
			return "", "", decErr
		}
		if len(pt) == 0 {
			return "", "", errRouterAdminMissing
		}
		return name, string(pt), nil
	}
	if plain != nil && *plain != "" {
		return name, *plain, nil
	}
	return "", "", errRouterAdminMissing
}

// ErrRouterAdminUnavailable is returned by RevealRouterAdminCredential when the
// router has not been bootstrapped yet (no named admin stored).
var ErrRouterAdminUnavailable = errRouterAdminMissing

// CanRevealRouterAdmin is owner-only: the named admin has full policy on the
// router, so admins/viewers of the org may not read it.
func CanRevealRouterAdmin(r auth.Role) bool { return r == auth.RoleOwner }

// RevealRouterAdminCredential returns the stored named router admin for an
// org owner and records an audit event (never the password). It never
// generates a credential: that would no longer match the router.
func (s *Service) RevealRouterAdminCredential(ctx context.Context, orgID, routerID, byUser uuid.UUID, role auth.Role) (string, string, error) {
	if _, err := s.GetRouter(ctx, orgID, routerID); err != nil {
		return "", "", err
	}
	if !CanRevealRouterAdmin(role) {
		return "", "", ErrForbidden
	}
	u, p, err := s.existingRouterAdmin(ctx, orgID, routerID)
	outcome := "success"
	if err != nil {
		outcome = "unavailable"
		if !errors.Is(err, errRouterAdminMissing) {
			outcome = "error"
		}
	}
	auditlog.RecordStandalone(ctx, s.pool, auditlog.Event{
		OrgID:       &orgID,
		ActorUserID: &byUser,
		Action:      "router.admin_credentials.reveal",
		EntityType:  "router",
		EntityID:    &routerID,
		Metadata:    map[string]any{"outcome": outcome, "admin_user": u},
	})
	if err != nil {
		if errors.Is(err, errRouterAdminMissing) {
			return "", "", ErrRouterAdminUnavailable
		}
		return "", "", err
	}
	return u, p, nil
}

// installNamedAdmin pushes the stored synops account over the tunnel as the
// edge API user. The password is not written into a script or a log line.
func (s *Service) installNamedAdmin(ctx context.Context, orgID, routerID uuid.UUID, user, pass string) (PushOutcome, error) {
	out, err := s.PushRouterOps(ctx, orgID, routerID, auth.RoleOwner, []ConfigOp{{
		Menu:   "/user",
		Action: OpActionEnsureNamedAdmin,
		Params: map[string]string{"name": user, "password": pass},
	}})
	out.Reason = redactCoAReason(out.Reason, pass, "")
	for i := range out.Results {
		out.Results[i].Error = redactCoAReason(out.Results[i].Error, pass, "")
		out.Results[i].Note = redactCoAReason(out.Results[i].Note, pass, "")
	}
	if err != nil {
		return out, fmt.Errorf("%s", redactCoAReason(err.Error(), pass, ""))
	}
	return out, nil
}

// InstallRouterAdmin creates the named admin on the router and, once that
// login works, disables the factory admin account.
func (s *Service) InstallRouterAdmin(ctx context.Context, orgID, routerID, byUser uuid.UUID, role auth.Role) (user string, installed, disabled bool, reason string, err error) {
	if !CanRevealRouterAdmin(role) {
		return "", false, false, "", ErrForbidden
	}
	user, pass, err := s.existingRouterAdmin(ctx, orgID, routerID)
	outcome := "success"
	defer func() {
		auditlog.RecordStandalone(ctx, s.pool, auditlog.Event{
			OrgID:       &orgID,
			ActorUserID: &byUser,
			Action:      "router.admin_credentials.install",
			EntityType:  "router",
			EntityID:    &routerID,
			Metadata:    map[string]any{"outcome": outcome, "admin_user": user, "installed": installed, "factory_admin_disabled": disabled},
		})
	}()
	if err != nil {
		outcome = "unavailable"
		if errors.Is(err, errRouterAdminMissing) {
			return "", false, false, "", ErrRouterAdminUnavailable
		}
		outcome = "error"
		return "", false, false, "", err
	}
	out, pushErr := s.installNamedAdmin(ctx, orgID, routerID, user, pass)
	if pushErr != nil {
		outcome = "error"
		return user, false, false, pushErr.Error(), nil
	}
	if !out.Applied {
		outcome = "not_installed"
		reason = out.Reason
		if reason == "" {
			reason = "named admin was not installed"
		}
		return user, false, false, reason, nil
	}
	installed = true
	disable, derr := s.PushGuardedAdminDisable(ctx, orgID, routerID)
	if derr != nil {
		outcome = "installed"
		return user, true, false, redactCoAReason(derr.Error(), pass, ""), nil
	}
	if !disable.Applied {
		outcome = "installed"
		reason = redactCoAReason(disable.Reason, pass, "")
		if reason == "" {
			reason = "factory admin was not disabled"
		}
		return user, true, false, reason, nil
	}
	return user, true, true, "", nil
}
