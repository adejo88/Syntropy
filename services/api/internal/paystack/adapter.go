package paystack

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/salanium/syntropy/services/api/internal/gateway"
)

// Adapter wraps Client as gateway.Gateway.
type Adapter struct {
	c *Client
}

// NewAdapter returns a Gateway for Paystack.
func NewAdapter(c *Client) *Adapter { return &Adapter{c: c} }

func (a *Adapter) Provider() string { return gateway.Paystack }

func (a *Adapter) Initialize(ctx context.Context, creds gateway.Credentials, req gateway.InitRequest) (gateway.InitResult, error) {
	init, err := a.c.Initialize(ctx, creds.SecretKey, InitRequest{
		Email:       req.Email,
		Amount:      req.AmountKobo,
		Reference:   req.Reference,
		Callback:    req.CallbackURL,
		Description: req.Description,
		Metadata:    req.Metadata,
	})
	if err != nil {
		return gateway.InitResult{}, err
	}
	return gateway.InitResult{
		CheckoutURL:       init.AuthorizationURL,
		ProviderReference: init.Reference,
		AccessCode:        init.AccessCode,
	}, nil
}

func (a *Adapter) Verify(ctx context.Context, creds gateway.Credentials, providerRef string) (gateway.VerifyResult, error) {
	out, err := a.c.Verify(ctx, creds.SecretKey, providerRef)
	if err != nil {
		return gateway.VerifyResult{}, err
	}
	return gateway.VerifyResult{
		Paid:     out.Paid,
		Currency: out.Currency, Environment: out.Environment, PaidAt: out.PaidAt, Status: out.Status,
		AmountKobo:        out.Amount,
		Channel:           out.Channel,
		ProviderTxID:      fmt.Sprintf("%d", out.ID),
		ProviderReference: firstNonEmpty(out.Reference, providerRef),
		Raw:               out.Raw,
	}, nil
}

func (a *Adapter) ParseWebhook(ctx context.Context, creds gateway.Credentials, headers http.Header, body []byte) (gateway.WebhookEvent, error) {
	_ = ctx
	sig := headers.Get("x-paystack-signature")
	if sig == "" {
		sig = headers.Get("X-Paystack-Signature")
	}
	if !a.c.mock {
		if sig == "" || !VerifyHMAC(creds.SecretKey, body, sig) {
			return gateway.WebhookEvent{}, fmt.Errorf("invalid paystack signature")
		}
	}
	var evt struct {
		Event string `json:"event"`
		Data  struct {
			ID                   json.RawMessage `json:"id"`
			Reference            string          `json:"reference"`
			TransactionReference string          `json:"transaction_reference"`
			Transaction          json.RawMessage `json:"transaction"`
			Amount               int64           `json:"amount"`
			Currency             string          `json:"currency"`
			Channel              string          `json:"channel"`
			Status               string          `json:"status"`
			RefundedAt           *time.Time      `json:"refunded_at"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &evt); err != nil {
		return gateway.WebhookEvent{}, err
	}
	ref := firstNonEmpty(evt.Data.TransactionReference, evt.Data.Reference)
	var transaction struct {
		Reference string `json:"reference"`
	}
	if json.Unmarshal(evt.Data.Transaction, &transaction) == nil && ref == "" {
		ref = transaction.Reference
	}
	id := strings.Trim(string(evt.Data.ID), "\"")
	if id == "null" {
		id = ""
	}
	kind := "ignore"
	status := evt.Data.Status
	switch {
	case evt.Event == "charge.success":
		if status == "success" || status == "" {
			kind = "paid"
		}
	case strings.HasPrefix(evt.Event, "refund."):
		kind = "refund"
		status = strings.TrimPrefix(evt.Event, "refund.")
	case strings.HasPrefix(evt.Event, "charge.dispute."):
		kind = "dispute"
		status = strings.TrimPrefix(evt.Event, "charge.dispute.")
	}
	var occurred time.Time
	if evt.Data.RefundedAt != nil {
		occurred = *evt.Data.RefundedAt
	}
	return gateway.WebhookEvent{AccountID: creds.AccountID, Environment: creds.Environment, Kind: kind, EventID: id, Status: status, Currency: evt.Data.Currency, OccurredAt: occurred, ProviderReference: ref, ProviderTxID: id, AmountKobo: evt.Data.Amount, Channel: evt.Data.Channel, Raw: body}, nil
}
