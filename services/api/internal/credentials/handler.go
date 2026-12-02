package credentials

import (
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/salanium/syntropy/services/api/internal/auditlog"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
	"github.com/salanium/syntropy/services/api/internal/platform/middleware"
)

// Handler serves credential routes.
type Handler struct {
	svc *Service
}

// NewHandler constructs credentials Handler.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// PutPaystack handles PUT /v1/orgs/me/paystack.
func (h *Handler) PutPaystack(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	var req struct {
		PublicKey string `json:"public_key"`
		Secret    string `json:"secret"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "CRED_INVALID_REQUEST", "Invalid JSON body")
		return
	}
	out, err := h.svc.PutPaystack(r.Context(), c.OrgID, c.UserID, c.Role, req.PublicKey, req.Secret)
	if err != nil {
		switch {
		case errors.Is(err, ErrForbidden):
			httpx.WriteError(w, http.StatusForbidden, "AUTH_FORBIDDEN", "Insufficient role")
		case errors.Is(err, ErrInvalidInput):
			httpx.WriteError(w, http.StatusBadRequest, "CRED_INVALID_REQUEST", "public_key and secret are required")
		default:
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to store Paystack credentials")
		}
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// GetPaystack handles GET /v1/orgs/me/paystack (masked).
func (h *Handler) GetPaystack(w http.ResponseWriter, r *http.Request) {
	c, ok := credentialReader(w, r)
	if !ok {
		return
	}
	out, err := h.svc.GetPaystack(r.Context(), c.OrgID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			httpx.WriteError(w, http.StatusNotFound, "CRED_NOT_FOUND", "Paystack credentials not configured")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to load Paystack credentials")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// PutComms handles PUT /v1/orgs/me/comms.
func (h *Handler) PutComms(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	var req struct {
		TermiiAPIKey     *string `json:"termii_api_key"`
		TermiiSenderID   *string `json:"termii_sender_id"`
		WhatsAppAPIURL   *string `json:"whatsapp_api_url"`
		WhatsAppToken    *string `json:"whatsapp_token"`
		TelegramBotToken *string `json:"telegram_bot_token"`
		TelegramChatID   *string `json:"telegram_chat_id"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "CRED_INVALID_REQUEST", "Invalid JSON body")
		return
	}
	out, err := h.svc.PutComms(r.Context(), c.OrgID, c.UserID, c.Role, PutCommsRequest{
		TermiiAPIKey:     req.TermiiAPIKey,
		TermiiSenderID:   req.TermiiSenderID,
		WhatsAppAPIURL:   req.WhatsAppAPIURL,
		WhatsAppToken:    req.WhatsAppToken,
		TelegramBotToken: req.TelegramBotToken,
		TelegramChatID:   req.TelegramChatID,
	})
	if err != nil {
		switch {
		case errors.Is(err, ErrForbidden):
			httpx.WriteError(w, http.StatusForbidden, "AUTH_FORBIDDEN", "Insufficient role")
		default:
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to store comms credentials")
		}
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// ListPaymentProviders GET /v1/orgs/me/payment-providers
func (h *Handler) ListPaymentProviders(w http.ResponseWriter, r *http.Request) {
	c, ok := credentialReader(w, r)
	if !ok {
		return
	}
	items, err := h.svc.ListProviders(r.Context(), c.OrgID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "list providers failed")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

// PutPaymentProvider PUT /v1/orgs/me/payment-providers/{provider}
func (h *Handler) PutPaymentProvider(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	provider := chi.URLParam(r, "provider")
	var req struct {
		Enabled      *bool  `json:"enabled"`
		Environment  string `json:"environment"`
		PublicKey    string `json:"public_key"`
		Secret       string `json:"secret"`
		APIKey       string `json:"api_key"`
		SecretKey    string `json:"secret_key"`
		ContractCode string `json:"contract_code"`
		MerchantID   string `json:"merchant_id"`
		ClientID     string `json:"client_id"`
		AccountID    string `json:"account_id"`
		SignatureKey string `json:"signature_key"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "CRED_INVALID_REQUEST", "Invalid JSON body")
		return
	}
	// Normalize secret field names
	secret := req.Secret
	if secret == "" {
		secret = req.SecretKey
	}
	out, err := h.svc.PutProvider(r.Context(), c.OrgID, c.UserID, c.Role, provider, PutProviderRequest{
		Enabled: req.Enabled, Environment: req.Environment,
		PublicKey: req.PublicKey, Secret: secret,
		APIKey: req.APIKey, SecretKey: secret, ContractCode: req.ContractCode,
		MerchantID: req.MerchantID, PublicKeyO: req.PublicKey, SecretKeyO: secret,
		ClientID: req.ClientID, AccountID: req.AccountID, SignatureKey: req.SignatureKey,
	})
	if err != nil {
		switch {
		case errors.Is(err, ErrForbidden):
			httpx.WriteError(w, http.StatusForbidden, "AUTH_FORBIDDEN", "Insufficient role")
		case errors.Is(err, ErrInvalidInput):
			msg := err.Error()
			if i := strings.Index(msg, ": "); i >= 0 {
				msg = strings.TrimSpace(msg[i+2:])
			}
			if msg == "" || msg == ErrInvalidInput.Error() {
				msg = "missing or invalid credentials for this provider"
			}
			httpx.WriteError(w, http.StatusBadRequest, "CRED_INVALID_REQUEST", msg)
		default:
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to store credentials")
		}
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// PatchPaymentProvider PATCH /v1/orgs/me/payment-providers/{provider}
func (h *Handler) PatchPaymentProvider(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	provider := chi.URLParam(r, "provider")
	var req struct {
		Enabled *bool `json:"enabled"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil || req.Enabled == nil {
		httpx.WriteError(w, http.StatusBadRequest, "CRED_INVALID_REQUEST", "enabled required")
		return
	}
	out, err := h.svc.PatchProviderEnabled(r.Context(), c.OrgID, c.Role, provider, *req.Enabled)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			httpx.WriteError(w, http.StatusNotFound, "CRED_NOT_FOUND", "Configure credentials first")
			return
		}
		if errors.Is(err, ErrForbidden) {
			httpx.WriteError(w, http.StatusForbidden, "AUTH_FORBIDDEN", "Insufficient role")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "patch failed")
		return
	}
	auditlog.RecordStandalone(r.Context(), h.svc.pool, auditlog.Event{
		OrgID:       &c.OrgID,
		ActorUserID: &c.UserID,
		Action:      "payment_provider.update",
		EntityType:  "payment_provider",
		EntityID:    nil,
		Metadata:    map[string]any{"provider": provider, "enabled": *req.Enabled},
	})
	httpx.WriteJSON(w, http.StatusOK, out)
}

// GetComms handles GET /v1/orgs/me/comms.
func (h *Handler) GetComms(w http.ResponseWriter, r *http.Request) {
	c, ok := credentialReader(w, r)
	if !ok {
		return
	}
	out, err := h.svc.GetComms(r.Context(), c.OrgID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			httpx.WriteError(w, http.StatusNotFound, "CRED_NOT_FOUND", "Comms credentials not configured")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to load comms credentials")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func credentialReader(w http.ResponseWriter, r *http.Request) (*auth.Claims, bool) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return nil, false
	}
	if !auth.CanManageCredentials(c.Role) {
		httpx.WriteError(w, http.StatusForbidden, "AUTH_FORBIDDEN", "Insufficient role")
		return nil, false
	}
	return c, true
}
