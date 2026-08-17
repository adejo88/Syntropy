package webhooks

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/credentials"
	"github.com/salanium/syntropy/services/api/internal/gateway"
	"github.com/salanium/syntropy/services/api/internal/metrics"
	"github.com/salanium/syntropy/services/api/internal/payments"
	"github.com/salanium/syntropy/services/api/internal/paystack"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
)

// Handler processes payment and telegram webhooks.
type Handler struct {
	pool     *pgxpool.Pool
	pay      *payments.Service
	creds    *credentials.Service
	gateways gateway.Registry
}

// NewHandler constructs webhook Handler.
func NewHandler(pool *pgxpool.Pool, pay *payments.Service, creds *credentials.Service) *Handler {
	return &Handler{pool: pool, pay: pay, creds: creds}
}

// WithGateways attaches multi-provider adapters for webhook parse.
func (h *Handler) WithGateways(reg gateway.Registry) *Handler {
	h.gateways = reg
	return h
}

// Paystack POST /v1/webhooks/paystack/{pathToken} (legacy path; still supported).
func (h *Handler) Paystack(w http.ResponseWriter, r *http.Request) {
	h.handleProvider(w, r, gateway.Paystack, chi.URLParam(r, "pathToken"))
}

// Provider POST /v1/webhooks/{provider}/{pathToken}
func (h *Handler) Provider(w http.ResponseWriter, r *http.Request) {
	provider := strings.ToLower(chi.URLParam(r, "provider"))
	pathToken := chi.URLParam(r, "pathToken")
	switch provider {
	case gateway.Paystack, gateway.Monnify, gateway.Opay:
		h.handleProvider(w, r, provider, pathToken)
	default:
		httpx.WriteError(w, http.StatusNotFound, "WEBHOOK_NOT_FOUND", "unknown provider")
	}
}

func (h *Handler) handleProvider(w http.ResponseWriter, r *http.Request, provider, pathToken string) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "WEBHOOK_INVALID", "body read failed")
		return
	}

	orgID, err := h.creds.ResolveOrgByWebhookToken(r.Context(), provider, pathToken)
	if err != nil {
		// Legacy paystack table only
		if provider == gateway.Paystack {
			err = h.pool.QueryRow(r.Context(), `
				SELECT org_id FROM paystack_credentials WHERE webhook_path_token = $1
			`, pathToken).Scan(&orgID)
		}
	}
	if err != nil || orgID == uuid.Nil {
		httpx.WriteError(w, http.StatusNotFound, "WEBHOOK_NOT_FOUND", "unknown path token")
		return
	}

	// Prefer gateway adapter when registered
	if gw := h.gateways.Get(provider); gw != nil {
		creds, err := h.creds.DecryptProviderForWebhook(r.Context(), orgID, provider)
		if err != nil && provider == gateway.Paystack {
			// Allow disabled-or-missing multi-row: still verify with legacy secret
			secret, e2 := h.creds.DecryptPaystackSecret(r.Context(), orgID)
			if e2 != nil {
				httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "credential load failed")
				return
			}
			creds = gateway.Credentials{Provider: gateway.Paystack, SecretKey: secret}
		} else if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "credential load failed")
			return
		}
		evt, err := gw.ParseWebhook(r.Context(), creds, r.Header, body)
		if err != nil {
			httpx.WriteError(w, http.StatusUnauthorized, "WEBHOOK_HMAC_INVALID", "invalid signature")
			return
		}
		switch evt.Kind {
		case "paid":
			// ACK-fast: persist + outbox. Worker verifies with the provider API.
			if err := h.pay.EnqueuePaidHint(r.Context(), orgID, payments.PaidHint{
				Provider:     provider,
				Reference:    evt.ProviderReference,
				ProviderTxID: evt.ProviderTxID,
				AmountKobo:   evt.AmountKobo,
				Channel:      evt.Channel,
				Raw:          body,
			}); err != nil {
				httpx.WriteError(w, http.StatusInternalServerError, "PAY_FULFILL_FAILED", "enqueue failed")
				return
			}
		case "refund", "dispute":
			if err := h.pay.RevokeByReference(r.Context(), orgID, evt.ProviderReference, evt.Kind); err != nil && err != payments.ErrNotFound {
				httpx.WriteError(w, http.StatusInternalServerError, "PAY_REVOKE_FAILED", "revoke failed")
				return
			}
		}
		metrics.IncWebhookAck()
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
		return
	}

	// Paystack-only fallback when no registry attached
	if provider != gateway.Paystack {
		httpx.WriteError(w, http.StatusNotImplemented, "WEBHOOK_UNSUPPORTED", "provider not wired")
		return
	}
	secret, err := h.creds.DecryptPaystackSecret(r.Context(), orgID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "credential load failed")
		return
	}
	sig := r.Header.Get("x-paystack-signature")
	if !paystack.VerifyHMAC(secret, body, sig) {
		httpx.WriteError(w, http.StatusUnauthorized, "WEBHOOK_HMAC_INVALID", "invalid signature")
		return
	}
	var evt struct {
		Event string `json:"event"`
		Data  struct {
			ID        int64  `json:"id"`
			Reference string `json:"reference"`
			Amount    int64  `json:"amount"`
			Channel   string `json:"channel"`
			Status    string `json:"status"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &evt); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "WEBHOOK_INVALID", "invalid json")
		return
	}
	switch evt.Event {
	case "charge.success":
		if evt.Data.Status == "success" || evt.Data.Status == "" {
			if err := h.pay.EnqueuePaidHint(r.Context(), orgID, payments.PaidHint{
				Provider:     gateway.Paystack,
				Reference:    evt.Data.Reference,
				ProviderTxID: strconv.FormatInt(evt.Data.ID, 10),
				AmountKobo:   evt.Data.Amount,
				Channel:      evt.Data.Channel,
				Raw:          body,
			}); err != nil {
				httpx.WriteError(w, http.StatusInternalServerError, "PAY_FULFILL_FAILED", "enqueue failed")
				return
			}
		}
	case "charge.refunded", "refund.processed", "charge.dispute.create", "charge.dispute.remind":
		if err := h.pay.RevokeByReference(r.Context(), orgID, evt.Data.Reference, evt.Event); err != nil && err != payments.ErrNotFound {
			httpx.WriteError(w, http.StatusInternalServerError, "PAY_REVOKE_FAILED", "revoke failed")
			return
		}
	}
	metrics.IncWebhookAck()
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// Telegram POST /v1/webhooks/telegram/{pathToken}
func (h *Handler) Telegram(w http.ResponseWriter, r *http.Request) {
	pathToken := chi.URLParam(r, "pathToken")
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "WEBHOOK_INVALID", "body read failed")
		return
	}
	var orgID uuid.UUID
	var chatID *string
	err = h.pool.QueryRow(r.Context(), `
		SELECT org_id, telegram_chat_id FROM comms_credentials
		WHERE telegram_webhook_path_token = $1
	`, pathToken).Scan(&orgID, &chatID)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "WEBHOOK_NOT_FOUND", "unknown path token")
		return
	}
	var update struct {
		Message struct {
			Chat struct {
				ID int64 `json:"id"`
			} `json:"chat"`
			Text string `json:"text"`
		} `json:"message"`
	}
	_ = json.Unmarshal(body, &update)
	if chatID != nil && *chatID != "" {
		// bound chat only (lab)
	}
	cmd := update.Message.Text
	reply := map[string]any{"ok": true, "command": cmd, "org_id": orgID}
	switch cmd {
	case "/sales", "/users", "/routers":
		reply["result"] = "ok"
		reply["note"] = "lab stub — wire metrics in later PR"
	}
	httpx.WriteJSON(w, http.StatusOK, reply)
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
