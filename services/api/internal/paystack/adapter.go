package paystack

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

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
		Paid:              out.Paid,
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
			ID        int64  `json:"id"`
			Reference string `json:"reference"`
			Amount    int64  `json:"amount"`
			Channel   string `json:"channel"`
			Status    string `json:"status"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &evt); err != nil {
		return gateway.WebhookEvent{}, err
	}
	kind := "ignore"
	switch evt.Event {
	case "charge.success":
		if evt.Data.Status == "success" || evt.Data.Status == "" {
			kind = "paid"
		}
	case "charge.refunded", "refund.processed":
		kind = "refund"
	case "charge.dispute.create", "charge.dispute.remind":
		kind = "dispute"
	}
	return gateway.WebhookEvent{
		Kind:              kind,
		ProviderReference: evt.Data.Reference,
		ProviderTxID:      fmt.Sprintf("%d", evt.Data.ID),
		AmountKobo:        evt.Data.Amount,
		Channel:           evt.Data.Channel,
		Raw:               body,
	}, nil
}
