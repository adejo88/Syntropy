package webhooks

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/auditlog"
	"github.com/salanium/syntropy/services/api/internal/auth"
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
	case gateway.Paystack, gateway.Monnify, gateway.Opay, gateway.Nomba:
		h.handleProvider(w, r, provider, pathToken)
	default:
		httpx.WriteError(w, http.StatusNotFound, "WEBHOOK_NOT_FOUND", "unknown provider")
	}
}

// auditWebhook records a payment-webhook receipt. Signature failures and
// unknown path tokens are the invalid-access attempts of the money path
// (PCI DSS 10.2.1.4); orgID is nil when the token resolved to no org.
func (h *Handler) auditWebhook(ctx context.Context, orgID *uuid.UUID, provider, event, reference, outcome, reason string) {
	meta := map[string]any{"provider": provider}
	if event != "" {
		meta["event"] = event
	}
	if reference != "" {
		meta["reference"] = reference
	}
	auditlog.RecordStandalone(ctx, h.pool, auditlog.Event{
		OrgID:      orgID,
		ActorType:  auditlog.ActorSystem,
		Action:     "payment.webhook",
		EntityType: "payment",
		Outcome:    outcome,
		Reason:     reason,
		Metadata:   meta,
	})
}

func (h *Handler) handleProvider(w http.ResponseWriter, r *http.Request, provider, pathToken string) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "WEBHOOK_INVALID", "body read failed")
		return
	}

	orgID, err := h.creds.ResolveOrgByWebhookToken(r.Context(), provider, pathToken)
	if err != nil || orgID == uuid.Nil {
		h.auditWebhook(r.Context(), nil, provider, "", "", auditlog.OutcomeDenied, "WEBHOOK_TOKEN_UNKNOWN")
		httpx.WriteError(w, http.StatusNotFound, "WEBHOOK_NOT_FOUND", "unknown path token")
		return
	}
	r = r.WithContext(auth.WithResolvedOrg(r.Context(), orgID))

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
			h.auditWebhook(r.Context(), &orgID, provider, "", "", auditlog.OutcomeDenied, "WEBHOOK_SIGNATURE_INVALID")
			httpx.WriteError(w, http.StatusUnauthorized, "WEBHOOK_HMAC_INVALID", "invalid signature")
			return
		}
		evt.AccountID = creds.AccountID
		evt.Environment = creds.Environment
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
				h.auditWebhook(r.Context(), &orgID, provider, evt.Kind, evt.ProviderReference, auditlog.OutcomeFailure, "PAYMENT_ENQUEUE_FAILED")
				httpx.WriteError(w, http.StatusInternalServerError, "PAY_FULFILL_FAILED", "enqueue failed")
				return
			}
		case "refund", "dispute":
			if err := h.pay.AcceptAdjustment(r.Context(), orgID, provider, evt); err != nil && err != payments.ErrNotFound {
				h.auditWebhook(r.Context(), &orgID, provider, evt.Kind, evt.ProviderReference, auditlog.OutcomeFailure, "PAYMENT_ADJUSTMENT_INBOX_FAILED")
				httpx.WriteError(w, http.StatusInternalServerError, "PAY_REVOKE_FAILED", "revoke failed")
				return
			}
		}
		h.auditWebhook(r.Context(), &orgID, provider, evt.Kind, evt.ProviderReference, auditlog.OutcomeSuccess, "")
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
		h.auditWebhook(r.Context(), &orgID, provider, "", "", auditlog.OutcomeDenied, "WEBHOOK_SIGNATURE_INVALID")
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
				h.auditWebhook(r.Context(), &orgID, provider, evt.Event, evt.Data.Reference, auditlog.OutcomeFailure, "PAYMENT_ENQUEUE_FAILED")
				httpx.WriteError(w, http.StatusInternalServerError, "PAY_FULFILL_FAILED", "enqueue failed")
				return
			}
		}
	case "refund.processed", "refund.pending", "refund.processing", "refund.failed", "charge.dispute.create", "charge.dispute.remind", "charge.dispute.resolve":
		normalized, e := paystack.NewAdapter(paystack.NewClient(false)).ParseWebhook(r.Context(), gateway.Credentials{SecretKey: secret}, r.Header, body)
		if e != nil {
			httpx.WriteError(w, http.StatusBadRequest, "WEBHOOK_INVALID", "invalid adjustment")
			return
		}
		if e = h.pay.AcceptAdjustment(r.Context(), orgID, provider, normalized); e != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "PAY_REVOKE_FAILED", "persist adjustment failed")
			return
		}

	}
	h.auditWebhook(r.Context(), &orgID, provider, evt.Event, evt.Data.Reference, auditlog.OutcomeSuccess, "")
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
	var orgPtr *uuid.UUID
	err = h.pool.QueryRow(r.Context(), `SELECT syntropy_webhook_org($1, 'telegram')`, pathToken).Scan(&orgPtr)
	if err != nil || orgPtr == nil || *orgPtr == uuid.Nil {
		httpx.WriteError(w, http.StatusNotFound, "WEBHOOK_NOT_FOUND", "unknown path token")
		return
	}
	orgID := *orgPtr
	r = r.WithContext(auth.WithResolvedOrg(r.Context(), orgID))
	var chatID *string
	err = h.pool.QueryRow(r.Context(), `
		SELECT telegram_chat_id FROM comms_credentials
		WHERE telegram_webhook_path_token = $1
	`, pathToken).Scan(&chatID)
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
	auditlog.RecordStandalone(r.Context(), h.pool, auditlog.Event{
		OrgID:      &orgID,
		ActorType:  auditlog.ActorSystem,
		Action:     "comms.telegram_webhook",
		EntityType: "comms",
		Metadata:   map[string]any{"command": cmd},
	})
	httpx.WriteJSON(w, http.StatusOK, reply)
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
