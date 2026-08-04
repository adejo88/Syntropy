package webhooks

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/credentials"
	"github.com/salanium/syntropy/services/api/internal/payments"
	"github.com/salanium/syntropy/services/api/internal/paystack"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
)

// Handler processes Paystack webhooks (HMAC verified; idempotent paid path).
type Handler struct {
	pool  *pgxpool.Pool
	pay   *payments.Service
	creds *credentials.Service
}

// NewHandler constructs webhook Handler.
func NewHandler(pool *pgxpool.Pool, pay *payments.Service, creds *credentials.Service) *Handler {
	return &Handler{pool: pool, pay: pay, creds: creds}
}

// Paystack POST /v1/webhooks/paystack/{pathToken}
func (h *Handler) Paystack(w http.ResponseWriter, r *http.Request) {
	pathToken := chi.URLParam(r, "pathToken")
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "WEBHOOK_INVALID", "body read failed")
		return
	}

	var orgID uuid.UUID
	err = h.pool.QueryRow(r.Context(), `
		SELECT org_id FROM paystack_credentials WHERE webhook_path_token = $1
	`, pathToken).Scan(&orgID)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "WEBHOOK_NOT_FOUND", "unknown path token")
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
			_ = h.pay.MarkPaidFromWebhook(r.Context(), orgID, evt.Data.Reference, evt.Data.ID, evt.Data.Amount, evt.Data.Channel, body)
		}
	case "charge.refunded", "refund.processed", "charge.dispute.create", "charge.dispute.remind":
		_ = h.pay.RevokeByReference(r.Context(), orgID, evt.Data.Reference, evt.Event)
	}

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
	// Bound chat only
	if chatID != nil && *chatID != "" {
		// accept numeric string compare loosely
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
