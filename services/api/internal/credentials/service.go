package credentials

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/kms"
)

var (
	ErrForbidden    = errors.New("forbidden")
	ErrInvalidInput = errors.New("invalid input")
	ErrNotFound     = errors.New("not found")
)

// Service stores encrypted org credentials.
type Service struct {
	pool          *pgxpool.Pool
	kms           kms.Provider
	publicAPIBase string
}

// NewService constructs credentials Service.
func NewService(pool *pgxpool.Pool, provider kms.Provider, publicAPIBase string) *Service {
	return &Service{pool: pool, kms: provider, publicAPIBase: publicAPIBase}
}

// PaystackPublic is the masked GET/PUT response.
type PaystackPublic struct {
	PublicKey  string    `json:"public_key"`
	WebhookURL string    `json:"webhook_url"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// PutPaystack encrypts secret and upserts paystack_credentials.
func (s *Service) PutPaystack(ctx context.Context, orgID, actor uuid.UUID, role auth.Role, publicKey, secret string) (PaystackPublic, error) {
	if !auth.CanManageCredentials(role) {
		return PaystackPublic{}, ErrForbidden
	}
	if publicKey == "" || secret == "" {
		return PaystackPublic{}, ErrInvalidInput
	}
	env, err := s.kms.Encrypt([]byte(secret))
	if err != nil {
		return PaystackPublic{}, err
	}
	token, err := randomToken(24)
	if err != nil {
		return PaystackPublic{}, err
	}

	var (
		pathToken string
		updated   time.Time
	)
	// Keep existing path token on update so operators do not reconfigure Paystack URL.
	err = s.pool.QueryRow(ctx, `
		INSERT INTO paystack_credentials (
			org_id, public_key, secret_ciphertext, secret_dek_wrapped,
			kms_key_id, key_version, webhook_path_token, updated_by_user_id, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NOW())
		ON CONFLICT (org_id) DO UPDATE SET
			public_key = EXCLUDED.public_key,
			secret_ciphertext = EXCLUDED.secret_ciphertext,
			secret_dek_wrapped = EXCLUDED.secret_dek_wrapped,
			kms_key_id = EXCLUDED.kms_key_id,
			key_version = EXCLUDED.key_version,
			updated_by_user_id = EXCLUDED.updated_by_user_id,
			updated_at = NOW()
		RETURNING webhook_path_token, updated_at
	`, orgID, publicKey, env.Ciphertext, env.DEKWrapped, env.KeyID, env.KeyVersion, token, actor).
		Scan(&pathToken, &updated)
	if err != nil {
		return PaystackPublic{}, err
	}

	_, _ = s.pool.Exec(ctx, `
		INSERT INTO audit_logs (org_id, actor_user_id, actor_type, action, entity_type, entity_id, metadata)
		VALUES ($1, $2, 'user', 'paystack_credentials.update', 'paystack_credentials', $1, jsonb_build_object('public_key_prefix', left($3, 12)))
	`, orgID, actor, publicKey)

	return PaystackPublic{
		PublicKey:  publicKey,
		WebhookURL: fmt.Sprintf("%s/v1/webhooks/paystack/%s", trimSlash(s.publicAPIBase), pathToken),
		UpdatedAt:  updated,
	}, nil
}

// GetPaystack returns public fields only.
func (s *Service) GetPaystack(ctx context.Context, orgID uuid.UUID) (PaystackPublic, error) {
	var (
		publicKey string
		pathToken string
		updated   time.Time
	)
	err := s.pool.QueryRow(ctx, `
		SELECT public_key, webhook_path_token, updated_at
		FROM paystack_credentials WHERE org_id = $1
	`, orgID).Scan(&publicKey, &pathToken, &updated)
	if errors.Is(err, pgx.ErrNoRows) {
		return PaystackPublic{}, ErrNotFound
	}
	if err != nil {
		return PaystackPublic{}, err
	}
	return PaystackPublic{
		PublicKey:  publicKey,
		WebhookURL: fmt.Sprintf("%s/v1/webhooks/paystack/%s", trimSlash(s.publicAPIBase), pathToken),
		UpdatedAt:  updated,
	}, nil
}

// CommsPublic is the masked comms response.
type CommsPublic struct {
	TermiiSenderID           *string   `json:"termii_sender_id,omitempty"`
	TermiiConfigured         bool      `json:"termii_configured"`
	WhatsAppAPIURL           *string   `json:"whatsapp_api_url,omitempty"`
	WhatsAppConfigured       bool      `json:"whatsapp_configured"`
	TelegramChatID           *string   `json:"telegram_chat_id,omitempty"`
	TelegramConfigured       bool      `json:"telegram_configured"`
	TelegramWebhookPathToken *string   `json:"telegram_webhook_path_token,omitempty"`
	UpdatedAt                time.Time `json:"updated_at"`
}

// PutCommsRequest holds optional comms secrets.
type PutCommsRequest struct {
	TermiiAPIKey     *string
	TermiiSenderID   *string
	WhatsAppAPIURL   *string
	WhatsAppToken    *string
	TelegramBotToken *string
	TelegramChatID   *string
}

// PutComms upserts encrypted comms credentials.
func (s *Service) PutComms(ctx context.Context, orgID, actor uuid.UUID, role auth.Role, req PutCommsRequest) (CommsPublic, error) {
	if !auth.CanManageCredentials(role) {
		return CommsPublic{}, ErrForbidden
	}

	var (
		termiiCT, termiiDEK []byte
		waCT, waDEK         []byte
		tgCT, tgDEK         []byte
	)
	if req.TermiiAPIKey != nil && *req.TermiiAPIKey != "" {
		env, err := s.kms.Encrypt([]byte(*req.TermiiAPIKey))
		if err != nil {
			return CommsPublic{}, err
		}
		termiiCT, termiiDEK = env.Ciphertext, env.DEKWrapped
	}
	if req.WhatsAppToken != nil && *req.WhatsAppToken != "" {
		env, err := s.kms.Encrypt([]byte(*req.WhatsAppToken))
		if err != nil {
			return CommsPublic{}, err
		}
		waCT, waDEK = env.Ciphertext, env.DEKWrapped
	}
	if req.TelegramBotToken != nil && *req.TelegramBotToken != "" {
		env, err := s.kms.Encrypt([]byte(*req.TelegramBotToken))
		if err != nil {
			return CommsPublic{}, err
		}
		tgCT, tgDEK = env.Ciphertext, env.DEKWrapped
	}

	tgPath, err := randomToken(16)
	if err != nil {
		return CommsPublic{}, err
	}

	_, err = s.pool.Exec(ctx, `
		INSERT INTO comms_credentials (
			org_id,
			termii_api_key_ciphertext, termii_api_key_dek_wrapped, termii_sender_id,
			whatsapp_api_url, whatsapp_token_ciphertext, whatsapp_token_dek_wrapped,
			telegram_bot_token_ciphertext, telegram_bot_token_dek_wrapped, telegram_chat_id,
			telegram_webhook_path_token, kms_key_id, key_version, updated_at
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, NOW()
		)
		ON CONFLICT (org_id) DO UPDATE SET
			termii_api_key_ciphertext = COALESCE(EXCLUDED.termii_api_key_ciphertext, comms_credentials.termii_api_key_ciphertext),
			termii_api_key_dek_wrapped = COALESCE(EXCLUDED.termii_api_key_dek_wrapped, comms_credentials.termii_api_key_dek_wrapped),
			termii_sender_id = COALESCE(EXCLUDED.termii_sender_id, comms_credentials.termii_sender_id),
			whatsapp_api_url = COALESCE(EXCLUDED.whatsapp_api_url, comms_credentials.whatsapp_api_url),
			whatsapp_token_ciphertext = COALESCE(EXCLUDED.whatsapp_token_ciphertext, comms_credentials.whatsapp_token_ciphertext),
			whatsapp_token_dek_wrapped = COALESCE(EXCLUDED.whatsapp_token_dek_wrapped, comms_credentials.whatsapp_token_dek_wrapped),
			telegram_bot_token_ciphertext = COALESCE(EXCLUDED.telegram_bot_token_ciphertext, comms_credentials.telegram_bot_token_ciphertext),
			telegram_bot_token_dek_wrapped = COALESCE(EXCLUDED.telegram_bot_token_dek_wrapped, comms_credentials.telegram_bot_token_dek_wrapped),
			telegram_chat_id = COALESCE(EXCLUDED.telegram_chat_id, comms_credentials.telegram_chat_id),
			telegram_webhook_path_token = COALESCE(comms_credentials.telegram_webhook_path_token, EXCLUDED.telegram_webhook_path_token),
			kms_key_id = EXCLUDED.kms_key_id,
			key_version = EXCLUDED.key_version,
			updated_at = NOW()
	`, orgID,
		nullBytes(termiiCT), nullBytes(termiiDEK), req.TermiiSenderID,
		req.WhatsAppAPIURL, nullBytes(waCT), nullBytes(waDEK),
		nullBytes(tgCT), nullBytes(tgDEK), req.TelegramChatID,
		tgPath, s.kms.KeyID(), s.kms.KeyVersion(),
	)
	if err != nil {
		return CommsPublic{}, err
	}

	_, _ = s.pool.Exec(ctx, `
		INSERT INTO audit_logs (org_id, actor_user_id, actor_type, action, entity_type, entity_id)
		VALUES ($1, $2, 'user', 'comms_credentials.update', 'comms_credentials', $1)
	`, orgID, actor)

	return s.GetComms(ctx, orgID)
}

// GetComms returns masked comms config.
func (s *Service) GetComms(ctx context.Context, orgID uuid.UUID) (CommsPublic, error) {
	var (
		sender, waURL, chatID, tgTok *string
		termiiCT, waCT, tgCT         []byte
		updated                      time.Time
	)
	err := s.pool.QueryRow(ctx, `
		SELECT termii_sender_id, termii_api_key_ciphertext,
		       whatsapp_api_url, whatsapp_token_ciphertext,
		       telegram_chat_id, telegram_bot_token_ciphertext,
		       telegram_webhook_path_token, updated_at
		FROM comms_credentials WHERE org_id = $1
	`, orgID).Scan(&sender, &termiiCT, &waURL, &waCT, &chatID, &tgCT, &tgTok, &updated)
	if errors.Is(err, pgx.ErrNoRows) {
		return CommsPublic{}, ErrNotFound
	}
	if err != nil {
		return CommsPublic{}, err
	}
	return CommsPublic{
		TermiiSenderID:           sender,
		TermiiConfigured:         len(termiiCT) > 0,
		WhatsAppAPIURL:           waURL,
		WhatsAppConfigured:       len(waCT) > 0,
		TelegramChatID:           chatID,
		TelegramConfigured:       len(tgCT) > 0,
		TelegramWebhookPathToken: tgTok,
		UpdatedAt:                updated,
	}, nil
}

// DecryptPaystackSecret is used by workers/tests only — never expose via HTTP.
func (s *Service) DecryptPaystackSecret(ctx context.Context, orgID uuid.UUID) (string, error) {
	var ct, dek []byte
	var keyID string
	var ver int
	err := s.pool.QueryRow(ctx, `
		SELECT secret_ciphertext, secret_dek_wrapped, kms_key_id, key_version
		FROM paystack_credentials WHERE org_id = $1
	`, orgID).Scan(&ct, &dek, &keyID, &ver)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	pt, err := s.kms.Decrypt(kms.Envelope{Ciphertext: ct, DEKWrapped: dek, KeyID: keyID, KeyVersion: ver})
	if err != nil {
		return "", err
	}
	return string(pt), nil
}

func randomToken(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "tok_" + base64.RawURLEncoding.EncodeToString(b), nil
}

func trimSlash(s string) string {
	for len(s) > 0 && s[len(s)-1] == '/' {
		s = s[:len(s)-1]
	}
	return s
}

func nullBytes(b []byte) any {
	if len(b) == 0 {
		return nil
	}
	return b
}
