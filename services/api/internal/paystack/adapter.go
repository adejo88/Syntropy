package paystack

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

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
	secret := creds.SecretKey
	init, err := a.c.Initialize(ctx, secret, InitRequest{
		Email:     req.Email,
		Amount:    req.AmountKobo,
		Reference: req.Reference,
		Callback:  req.CallbackURL,
		Metadata:  req.Metadata,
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
	if a.c.mock {
		return gateway.VerifyResult{Paid: true, ProviderReference: providerRef, ProviderTxID: "mock-ps-" + providerRef}, nil
	}
	// Minimal verify via Paystack API
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, a.c.base+"/transaction/verify/"+providerRef, nil)
	if err != nil {
		return gateway.VerifyResult{}, err
	}
	httpReq.Header.Set("Authorization", "Bearer "+creds.SecretKey)
	res, err := a.c.http.Do(httpReq)
	if err != nil {
		return gateway.VerifyResult{}, err
	}
	defer res.Body.Close()
	var out struct {
		Data struct {
			Status  string `json:"status"`
			Amount  int64  `json:"amount"`
			Channel string `json:"channel"`
			ID      int64  `json:"id"`
			Reference string `json:"reference"`
		} `json:"data"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return gateway.VerifyResult{}, err
	}
	return gateway.VerifyResult{
		Paid:              strings.EqualFold(out.Data.Status, "success"),
		AmountKobo:        out.Data.Amount,
		Channel:           out.Data.Channel,
		ProviderTxID:      fmt.Sprintf("%d", out.Data.ID),
		ProviderReference: firstNonEmpty(out.Data.Reference, providerRef),
	}, nil
}

func (a *Adapter) ParseWebhook(ctx context.Context, creds gateway.Credentials, headers http.Header, body []byte) (gateway.WebhookEvent, error) {
	_ = ctx
	sig := headers.Get("x-paystack-signature")
	if !a.c.mock && !VerifyHMAC(creds.SecretKey, body, sig) {
		return gateway.WebhookEvent{}, fmt.Errorf("invalid paystack signature")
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
	case "charge.refunded", "refund.processed", "charge.dispute.create", "charge.dispute.remind":
		kind = "refund"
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

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
