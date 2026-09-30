package fleet

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/salanium/syntropy/services/api/internal/kms"
)

// EnsureMACAuthPassword returns (creating if needed) the per-router hotspot
// MAC-auth password used by login-by=mac (HP-16). KMS-wrapped like the ROS API
// password; plaintext column only when KMS is unavailable (lab).
func (s *Service) EnsureMACAuthPassword(ctx context.Context, orgID, routerID uuid.UUID) (string, error) {
	var (
		plain   *string
		ct, dek []byte
		keyID   *string
		ver     *int
	)
	err := s.pool.QueryRow(ctx, `
		SELECT mac_auth_password, mac_auth_password_ciphertext, mac_auth_password_dek_wrapped,
		       mac_auth_password_kms_key_id, mac_auth_password_key_version
		FROM routers WHERE id = $1 AND org_id = $2
	`, routerID, orgID).Scan(&plain, &ct, &dek, &keyID, &ver)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	if len(ct) > 0 && s.kms != nil {
		if pt, err := s.kms.Decrypt(kms.Envelope{
			Ciphertext: ct, DEKWrapped: dek, KeyID: derefStr(keyID), KeyVersion: derefInt(ver),
		}, kms.AAD(orgID, kms.PurposeMACAuth)); err == nil {
			return string(pt), nil
		}
	}
	if plain != nil && *plain != "" {
		return *plain, nil
	}
	b := make([]byte, 18)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	pass := base64.RawURLEncoding.EncodeToString(b)
	if s.kms != nil {
		env, err := s.kms.Encrypt([]byte(pass), kms.AAD(orgID, kms.PurposeMACAuth))
		if err != nil {
			return "", err
		}
		_, err = s.pool.Exec(ctx, `
			UPDATE routers SET
				mac_auth_password = NULL,
				mac_auth_password_ciphertext = $3,
				mac_auth_password_dek_wrapped = $4,
				mac_auth_password_kms_key_id = $5,
				mac_auth_password_key_version = $6,
				updated_at = NOW()
			WHERE id = $1 AND org_id = $2
		`, routerID, orgID, env.Ciphertext, env.DEKWrapped, env.KeyID, env.KeyVersion)
		return pass, err
	}
	_, err = s.pool.Exec(ctx, `
		UPDATE routers SET mac_auth_password = $3, updated_at = NOW() WHERE id = $1 AND org_id = $2
	`, routerID, orgID, pass)
	return pass, err
}
