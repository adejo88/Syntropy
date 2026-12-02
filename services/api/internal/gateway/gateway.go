package gateway

import (
	"context"
	"github.com/google/uuid"
	"net/http"
	"time"
)

// Provider identifiers.
const (
	Paystack = "paystack"
	Monnify  = "monnify"
	Opay     = "opay"
	Nomba    = "nomba"
)

// InitRequest starts a hosted checkout.
type InitRequest struct {
	Email        string
	AmountKobo   int64
	Reference    string // merchant-generated unique ref
	CallbackURL  string
	WebhookURL   string // server-to-server notify (OPay callbackUrl)
	CustomerName string
	Phone        string
	Description  string // customer-facing narration, e.g. "WiFi access — Daily"
	Metadata     map[string]any
	// Monnify
	ContractCode string
}

// InitResult is provider-normalized checkout bootstrap.
type InitResult struct {
	CheckoutURL       string
	ProviderReference string
	AccessCode        string
	Metadata          map[string]any
}

// VerifyResult is server-side confirmation.
type VerifyResult struct {
	Currency          string
	Environment       string
	Status            string
	PaidAt            time.Time
	Paid              bool
	AmountKobo        int64
	Channel           string
	ProviderTxID      string
	ProviderReference string
	Raw               []byte
}

// WebhookEvent is a normalized inbound notification.
type WebhookEvent struct {
	AccountID         uuid.UUID
	Environment       string
	EventID           string
	Status            string
	Currency          string
	OccurredAt        time.Time
	Kind              string // paid | refund | dispute | ignore
	ProviderReference string
	ProviderTxID      string
	AmountKobo        int64
	Channel           string
	Raw               []byte
}

// Credentials are decrypted secrets + public config for one org provider.
type Credentials struct {
	AccountID   uuid.UUID
	Provider    string
	Environment string // test | live
	// Shared
	SecretKey string
	// Paystack
	PublicKey string
	// Monnify
	APIKey       string
	ContractCode string
	// OPay
	MerchantID string
	PublicKeyO string
	// Nomba
	ClientID       string
	NombaAccountID string
	SignatureKey   string
}

// Gateway is a payment service provider adapter.
type Gateway interface {
	Provider() string
	Initialize(ctx context.Context, creds Credentials, req InitRequest) (InitResult, error)
	Verify(ctx context.Context, creds Credentials, providerRef string) (VerifyResult, error)
	ParseWebhook(ctx context.Context, creds Credentials, headers http.Header, body []byte) (WebhookEvent, error)
}

// Registry maps provider id → implementation.
type Registry map[string]Gateway

// Get returns gateway or nil.
func (r Registry) Get(provider string) Gateway {
	if r == nil {
		return nil
	}
	return r[provider]
}
