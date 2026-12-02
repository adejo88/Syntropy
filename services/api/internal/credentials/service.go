package credentials

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/gateway"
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
	env, err := s.kms.Encrypt([]byte(secret), kms.AAD(orgID, kms.PurposePaystack))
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
		env, err := s.kms.Encrypt([]byte(*req.TermiiAPIKey), kms.AAD(orgID, kms.PurposeCommsTermii))
		if err != nil {
			return CommsPublic{}, err
		}
		termiiCT, termiiDEK = env.Ciphertext, env.DEKWrapped
	}
	if req.WhatsAppToken != nil && *req.WhatsAppToken != "" {
		env, err := s.kms.Encrypt([]byte(*req.WhatsAppToken), kms.AAD(orgID, kms.PurposeCommsWhatsApp))
		if err != nil {
			return CommsPublic{}, err
		}
		waCT, waDEK = env.Ciphertext, env.DEKWrapped
	}
	if req.TelegramBotToken != nil && *req.TelegramBotToken != "" {
		env, err := s.kms.Encrypt([]byte(*req.TelegramBotToken), kms.AAD(orgID, kms.PurposeCommsTelegram))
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
	// Prefer multi-provider table
	var ct, dek []byte
	var keyID string
	var ver int
	err := s.pool.QueryRow(ctx, `
		SELECT secrets_ciphertext, secrets_dek_wrapped, secrets_kms_key_id, secrets_key_version
		FROM payment_provider_credentials WHERE org_id = $1 AND provider = 'paystack'
	`, orgID).Scan(&ct, &dek, &keyID, &ver)
	if err == nil && len(ct) > 0 {
		pt, err := s.kms.Decrypt(kms.Envelope{Ciphertext: ct, DEKWrapped: dek, KeyID: keyID, KeyVersion: ver}, kms.AAD(orgID, kms.PurposeProviderSecrets))
		if err != nil {
			return "", err
		}
		var secrets map[string]string
		if json.Unmarshal(pt, &secrets) == nil && secrets["secret_key"] != "" {
			return secrets["secret_key"], nil
		}
	}
	// Legacy table
	err = s.pool.QueryRow(ctx, `
		SELECT secret_ciphertext, secret_dek_wrapped, kms_key_id, key_version
		FROM paystack_credentials WHERE org_id = $1
	`, orgID).Scan(&ct, &dek, &keyID, &ver)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	pt, err := s.kms.Decrypt(kms.Envelope{Ciphertext: ct, DEKWrapped: dek, KeyID: keyID, KeyVersion: ver}, kms.AAD(orgID, kms.PurposePaystack))
	if err != nil {
		return "", err
	}
	return string(pt), nil
}

// ProviderPublic is masked multi-gateway credential view.
type ProviderPublic struct {
	Provider     string         `json:"provider"`
	Enabled      bool           `json:"enabled"`
	Environment  string         `json:"environment"`
	PublicConfig map[string]any `json:"public_config"`
	WebhookURL   string         `json:"webhook_url"`
	Configured   bool           `json:"configured"`
	UpdatedAt    time.Time      `json:"updated_at"`
}

// ListProviders returns all three providers with status for the org.
func (s *Service) ListProviders(ctx context.Context, orgID uuid.UUID) ([]ProviderPublic, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT provider, enabled, environment, public_config, webhook_path_token,
		       secrets_ciphertext IS NOT NULL, updated_at
		FROM payment_provider_credentials WHERE org_id = $1
	`, orgID)
	if err != nil {
		// Table may not exist yet — fall back to legacy paystack only
		return s.listProvidersLegacy(ctx, orgID)
	}
	defer rows.Close()
	byProv := map[string]ProviderPublic{}
	for rows.Next() {
		var p ProviderPublic
		var tok string
		var cfg []byte
		var hasSecret bool
		if err := rows.Scan(&p.Provider, &p.Enabled, &p.Environment, &cfg, &tok, &hasSecret, &p.UpdatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(cfg, &p.PublicConfig)
		if p.PublicConfig == nil {
			p.PublicConfig = map[string]any{}
		}
		p.Configured = hasSecret || len(p.PublicConfig) > 0
		p.WebhookURL = fmt.Sprintf("%s/v1/webhooks/%s/%s", trimSlash(s.publicAPIBase), p.Provider, tok)
		byProv[p.Provider] = p
	}
	// Ensure all providers appear
	out := make([]ProviderPublic, 0, 4)
	for _, id := range []string{gateway.Paystack, gateway.Monnify, gateway.Opay, gateway.Nomba} {
		if p, ok := byProv[id]; ok {
			out = append(out, p)
			continue
		}
		// Legacy paystack
		if id == gateway.Paystack {
			if lp, err := s.GetPaystack(ctx, orgID); err == nil {
				out = append(out, ProviderPublic{
					Provider:     gateway.Paystack,
					Enabled:      true,
					Environment:  envFromPK(lp.PublicKey),
					PublicConfig: map[string]any{"public_key": lp.PublicKey},
					WebhookURL:   lp.WebhookURL,
					Configured:   true,
					UpdatedAt:    lp.UpdatedAt,
				})
				continue
			}
		}
		out = append(out, ProviderPublic{
			Provider: id, Enabled: false, Environment: "test",
			PublicConfig: map[string]any{}, Configured: false,
		})
	}
	return out, nil
}

func (s *Service) listProvidersLegacy(ctx context.Context, orgID uuid.UUID) ([]ProviderPublic, error) {
	out := []ProviderPublic{
		{Provider: gateway.Paystack, Environment: "test", PublicConfig: map[string]any{}},
		{Provider: gateway.Monnify, Environment: "test", PublicConfig: map[string]any{}},
		{Provider: gateway.Opay, Environment: "test", PublicConfig: map[string]any{}},
		{Provider: gateway.Nomba, Environment: "test", PublicConfig: map[string]any{}},
	}
	if lp, err := s.GetPaystack(ctx, orgID); err == nil {
		out[0] = ProviderPublic{
			Provider: gateway.Paystack, Enabled: true, Environment: envFromPK(lp.PublicKey),
			PublicConfig: map[string]any{"public_key": lp.PublicKey},
			WebhookURL:   lp.WebhookURL, Configured: true, UpdatedAt: lp.UpdatedAt,
		}
	}
	return out, nil
}

// PutProviderRequest upserts multi-gateway credentials.
type PutProviderRequest struct {
	Enabled     *bool
	Environment string
	// Paystack
	PublicKey string
	Secret    string
	// Monnify
	APIKey       string
	SecretKey    string
	ContractCode string
	// OPay
	MerchantID string
	PublicKeyO string
	SecretKeyO string
	// Nomba
	ClientID     string
	AccountID    string
	SignatureKey string
}

// PutProvider stores encrypted secrets for a provider.
func (s *Service) PutProvider(ctx context.Context, orgID, actor uuid.UUID, role auth.Role, provider string, req PutProviderRequest) (ProviderPublic, error) {
	if !auth.CanManageCredentials(role) {
		return ProviderPublic{}, ErrForbidden
	}
	if provider != gateway.Paystack && provider != gateway.Monnify && provider != gateway.Opay && provider != gateway.Nomba {
		return ProviderPublic{}, ErrInvalidInput
	}
	env := req.Environment
	if env == "" {
		env = "test"
	}
	publicCfg := map[string]any{}
	secrets := map[string]string{}

	switch provider {
	case gateway.Paystack:
		if err := validatePaystackKeys(req.PublicKey, req.Secret); err != nil {
			return ProviderPublic{}, err
		}
		if strings.HasPrefix(req.PublicKey, "pk_live_") {
			env = "live"
		} else {
			env = "test"
		}
		publicCfg["public_key"] = req.PublicKey
		secrets["secret_key"] = req.Secret
		// dual-write legacy table for backward compat
		_, _ = s.PutPaystack(ctx, orgID, actor, role, req.PublicKey, req.Secret)
	case gateway.Monnify:
		if req.APIKey == "" || req.SecretKey == "" || req.ContractCode == "" {
			return ProviderPublic{}, ErrInvalidInput
		}
		if !strings.HasPrefix(req.APIKey, "MK_TEST_") && !strings.HasPrefix(req.APIKey, "MK_PROD_") {
			return ProviderPublic{}, fmt.Errorf("%w: monnify API key must start with MK_TEST_ or MK_PROD_", ErrInvalidInput)
		}
		if strings.HasPrefix(req.APIKey, "MK_PROD_") {
			env = "live"
		} else {
			env = "test"
		}
		publicCfg["api_key"] = req.APIKey
		publicCfg["contract_code"] = req.ContractCode
		secrets["secret_key"] = req.SecretKey
	case gateway.Opay:
		if req.MerchantID == "" || req.SecretKeyO == "" || req.PublicKeyO == "" {
			return ProviderPublic{}, ErrInvalidInput
		}
		if !strings.HasPrefix(req.PublicKeyO, "OPAYPUB") {
			return ProviderPublic{}, fmt.Errorf("%w: OPay public key must start with OPAYPUB", ErrInvalidInput)
		}
		publicCfg["merchant_id"] = req.MerchantID
		publicCfg["public_key"] = req.PublicKeyO
		secrets["secret_key"] = req.SecretKeyO
	case gateway.Nomba:
		if req.ClientID == "" || req.SecretKey == "" || req.AccountID == "" || req.SignatureKey == "" {
			return ProviderPublic{}, fmt.Errorf("%w: nomba client_id, client_secret, account_id and signature_key are required", ErrInvalidInput)
		}
		publicCfg["account_id"] = req.AccountID
		secrets["client_id"] = req.ClientID
		secrets["secret_key"] = req.SecretKey
		secrets["signature_key"] = req.SignatureKey
	}

	secJSON, _ := json.Marshal(secrets)
	secEnv, err := s.kms.Encrypt(secJSON, kms.AAD(orgID, kms.PurposeProviderSecrets))
	if err != nil {
		return ProviderPublic{}, err
	}
	token, err := randomToken(24)
	if err != nil {
		return ProviderPublic{}, err
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	pubJSON, _ := json.Marshal(publicCfg)

	var (
		pathToken string
		updated   time.Time
		en        bool
		environ   string
	)
	err = s.pool.QueryRow(ctx, `
		INSERT INTO payment_provider_credentials (
			org_id, provider, enabled, environment, public_config,
			secrets_ciphertext, secrets_dek_wrapped, secrets_kms_key_id, secrets_key_version,
			webhook_path_token, updated_by_user_id, updated_at
		) VALUES ($1,$2,$3,$4,$5::jsonb,$6,$7,$8,$9,$10,$11,NOW())
		ON CONFLICT (org_id, provider) DO UPDATE SET
			enabled = EXCLUDED.enabled,
			environment = EXCLUDED.environment,
			public_config = EXCLUDED.public_config,
			secrets_ciphertext = EXCLUDED.secrets_ciphertext,
			secrets_dek_wrapped = EXCLUDED.secrets_dek_wrapped,
			secrets_kms_key_id = EXCLUDED.secrets_kms_key_id,
			secrets_key_version = EXCLUDED.secrets_key_version,
			updated_by_user_id = EXCLUDED.updated_by_user_id,
			updated_at = NOW()
		RETURNING webhook_path_token, enabled, environment, updated_at
	`, orgID, provider, enabled, env, string(pubJSON),
		secEnv.Ciphertext, secEnv.DEKWrapped, secEnv.KeyID, secEnv.KeyVersion, token, actor,
	).Scan(&pathToken, &en, &environ, &updated)
	if err != nil {
		return ProviderPublic{}, err
	}
	_, _ = s.pool.Exec(ctx, `
		INSERT INTO audit_logs (org_id, actor_user_id, actor_type, action, entity_type, entity_id, metadata)
		VALUES ($1,$2,'user','payment_provider.update','payment_provider',$1,jsonb_build_object('provider',$3))
	`, orgID, actor, provider)

	return ProviderPublic{
		Provider:     provider,
		Enabled:      en,
		Environment:  environ,
		PublicConfig: publicCfg,
		WebhookURL:   fmt.Sprintf("%s/v1/webhooks/%s/%s", trimSlash(s.publicAPIBase), provider, pathToken),
		Configured:   true,
		UpdatedAt:    updated,
	}, nil
}

// PatchProviderEnabled toggles enabled without rotating secrets.
func (s *Service) PatchProviderEnabled(ctx context.Context, orgID uuid.UUID, role auth.Role, provider string, enabled bool) (ProviderPublic, error) {
	if !auth.CanManageCredentials(role) {
		return ProviderPublic{}, ErrForbidden
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE payment_provider_credentials SET enabled = $3, updated_at = NOW()
		WHERE org_id = $1 AND provider = $2
	`, orgID, provider, enabled)
	if err != nil {
		return ProviderPublic{}, err
	}
	if tag.RowsAffected() == 0 {
		return ProviderPublic{}, ErrNotFound
	}
	list, err := s.ListProviders(ctx, orgID)
	if err != nil {
		return ProviderPublic{}, err
	}
	for _, p := range list {
		if p.Provider == provider {
			return p, nil
		}
	}
	return ProviderPublic{}, ErrNotFound
}

// DecryptProvider returns full credentials for checkout init (enabled only).
func (s *Service) DecryptProvider(ctx context.Context, orgID uuid.UUID, provider string) (gateway.Credentials, error) {
	return s.decryptProvider(ctx, orgID, provider, true)
}

// DecryptProviderForWebhook returns credentials even if the provider was disabled
// so in-flight checkouts can still be fulfilled.
func (s *Service) DecryptProviderForWebhook(ctx context.Context, orgID uuid.UUID, provider string) (gateway.Credentials, error) {
	return s.decryptProvider(ctx, orgID, provider, false)
}

func (s *Service) decryptProvider(ctx context.Context, orgID uuid.UUID, provider string, requireEnabled bool) (gateway.Credentials, error) {
	var (
		accountID uuid.UUID
		envName   string
		pubJSON   []byte
		ct, dek   []byte
		keyID     string
		ver       int
		enabled   bool
	)
	err := s.pool.QueryRow(ctx, `
		SELECT account_id, enabled, environment, public_config, secrets_ciphertext, secrets_dek_wrapped, secrets_kms_key_id, secrets_key_version
		FROM payment_provider_credentials WHERE org_id = $1 AND provider = $2
	`, orgID, provider).Scan(&accountID, &enabled, &envName, &pubJSON, &ct, &dek, &keyID, &ver)
	if errors.Is(err, pgx.ErrNoRows) {
		if provider == gateway.Paystack {
			return s.decryptPaystackLegacyAsGateway(ctx, orgID)
		}
		return gateway.Credentials{}, ErrNotFound
	}
	if err != nil {
		return gateway.Credentials{}, err
	}
	if requireEnabled && !enabled {
		return gateway.Credentials{}, ErrNotFound
	}
	var public map[string]any
	_ = json.Unmarshal(pubJSON, &public)
	var secrets map[string]string
	if len(ct) > 0 {
		pt, err := s.kms.Decrypt(kms.Envelope{Ciphertext: ct, DEKWrapped: dek, KeyID: keyID, KeyVersion: ver}, kms.AAD(orgID, kms.PurposeProviderSecrets))
		if err != nil {
			return gateway.Credentials{}, err
		}
		_ = json.Unmarshal(pt, &secrets)
	}
	if secrets == nil {
		secrets = map[string]string{}
	}
	c := gateway.Credentials{AccountID: accountID,
		Provider:    provider,
		Environment: envName,
		SecretKey:   secrets["secret_key"],
	}
	if v, ok := public["public_key"].(string); ok {
		c.PublicKey = v
		c.PublicKeyO = v
	}
	if v, ok := public["api_key"].(string); ok {
		c.APIKey = v
	}
	if v, ok := public["contract_code"].(string); ok {
		c.ContractCode = v
	}
	if v, ok := public["merchant_id"].(string); ok {
		c.MerchantID = v
	}
	if v, ok := public["account_id"].(string); ok {
		c.NombaAccountID = v
	}
	c.ClientID = secrets["client_id"]
	c.SignatureKey = secrets["signature_key"]
	return c, nil
}

// ResolveOrgByWebhookToken finds org for provider webhook path.
func (s *Service) ResolveOrgByWebhookToken(ctx context.Context, provider, pathToken string) (uuid.UUID, error) {
	var orgID *uuid.UUID
	err := s.pool.QueryRow(ctx, `SELECT syntropy_webhook_org($1, $2)`, pathToken, provider).Scan(&orgID)
	if err != nil {
		return uuid.Nil, err
	}
	if orgID == nil || *orgID == uuid.Nil {
		return uuid.Nil, ErrNotFound
	}
	return *orgID, nil
}

// ListEnabledProvidersForOrg returns providers usable at checkout.
func (s *Service) ListEnabledProvidersForOrg(ctx context.Context, orgID uuid.UUID) ([]ProviderPublic, error) {
	all, err := s.ListProviders(ctx, orgID)
	if err != nil {
		return nil, err
	}
	var out []ProviderPublic
	for _, p := range all {
		if p.Enabled && p.Configured {
			out = append(out, p)
		}
	}
	return out, nil
}

func (s *Service) decryptPaystackLegacyAsGateway(ctx context.Context, orgID uuid.UUID) (gateway.Credentials, error) {
	var ct, dek []byte
	var keyID, publicKey string
	var ver int
	err := s.pool.QueryRow(ctx, `
		SELECT public_key, secret_ciphertext, secret_dek_wrapped, kms_key_id, key_version
		FROM paystack_credentials WHERE org_id = $1
	`, orgID).Scan(&publicKey, &ct, &dek, &keyID, &ver)
	if errors.Is(err, pgx.ErrNoRows) {
		return gateway.Credentials{}, ErrNotFound
	}
	if err != nil {
		return gateway.Credentials{}, err
	}
	pt, err := s.kms.Decrypt(kms.Envelope{Ciphertext: ct, DEKWrapped: dek, KeyID: keyID, KeyVersion: ver}, kms.AAD(orgID, kms.PurposePaystack))
	if err != nil {
		return gateway.Credentials{}, err
	}
	return gateway.Credentials{
		Provider: gateway.Paystack, Environment: envFromPK(publicKey),
		PublicKey: publicKey, SecretKey: string(pt),
	}, nil
}

func validatePaystackKeys(publicKey, secret string) error {
	pk := strings.TrimSpace(publicKey)
	sk := strings.TrimSpace(secret)
	if pk == "" || sk == "" {
		return fmt.Errorf("%w: public key and secret key are required", ErrInvalidInput)
	}
	if !strings.HasPrefix(pk, "pk_test_") && !strings.HasPrefix(pk, "pk_live_") {
		return fmt.Errorf("%w: Paystack public key must start with pk_test_ or pk_live_ (not an email)", ErrInvalidInput)
	}
	if !strings.HasPrefix(sk, "sk_test_") && !strings.HasPrefix(sk, "sk_live_") {
		return fmt.Errorf("%w: Paystack secret key must start with sk_test_ or sk_live_", ErrInvalidInput)
	}
	livePK := strings.HasPrefix(pk, "pk_live_")
	liveSK := strings.HasPrefix(sk, "sk_live_")
	if livePK != liveSK {
		return fmt.Errorf("%w: public and secret keys must both be test or both be live", ErrInvalidInput)
	}
	return nil
}

func envFromPK(pk string) string {
	if len(pk) > 8 && pk[:7] == "pk_live" {
		return "live"
	}
	return "test"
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
