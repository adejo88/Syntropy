package platformbilling

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/paystack"
)

var (
	errSignature    = errors.New("invalid signature")
	errInvalidEvent = errors.New("invalid event")
)

type applyBody struct {
	Outcome      string `json:"outcome"`
	OrgID        string `json:"org_id"`
	ReplaceCode  string `json:"replace_code"`
	ReplaceToken string `json:"replace_token"`
}

type parsedEvent struct {
	Name          string
	OrgID         *uuid.UUID
	Amount        *int64
	Reference     string
	Invoice       string
	Customer      string
	Subscription  string
	EmailToken    string
	PeriodEnd     *time.Time
	EventAt       *time.Time
	InvoiceStatus string
}

// Webhook verifies Syntropy's Paystack signature and applies one event.
// The browser return URL is not proof of payment.
func (s *OwnerService) Webhook(ctx context.Context, body []byte, signature string) error {
	if s == nil || strings.TrimSpace(s.cfg.Secret) == "" || !paystack.VerifyHMAC(s.cfg.Secret, body, signature) {
		return errSignature
	}
	ev, err := parsePaystackEvent(body)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(body)
	var raw string
	if err := s.pool.QueryRow(ctx, `
		SELECT syntropy_platform_apply_webhook_v2(
			$1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14
		)
	`, hexKey(sum[:]), ev.Name, ev.OrgID, ev.Amount, ev.Reference, ev.Invoice, ev.Customer,
		ev.Subscription, ev.EmailToken, ev.PeriodEnd, ev.EventAt, sum[:], s.cfg.PastDueDays, ev.InvoiceStatus,
	).Scan(&raw); err != nil {
		return err
	}
	var applied applyBody
	if err := json.Unmarshal([]byte(raw), &applied); err != nil {
		return err
	}
	if applied.Outcome == "applied" && applied.ReplaceCode != "" && applied.ReplaceToken != "" {
		orgID, err := uuid.Parse(applied.OrgID)
		if err == nil {
			s.stopReplaced(ctx, orgID, applied.ReplaceCode, applied.ReplaceToken)
		}
	}
	return nil
}

func hexKey(sum []byte) string {
	const digits = "0123456789abcdef"
	out := make([]byte, len(sum)*2)
	for i, b := range sum {
		out[i*2] = digits[b>>4]
		out[i*2+1] = digits[b&0x0f]
	}
	return "ps_" + string(out)
}

func parsePaystackEvent(body []byte) (parsedEvent, error) {
	var envelope struct {
		Event string          `json:"event"`
		Data  json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return parsedEvent{}, errInvalidEvent
	}
	name := strings.TrimSpace(envelope.Event)
	if name == "" {
		return parsedEvent{}, errInvalidEvent
	}
	var data map[string]any
	if len(envelope.Data) > 0 && string(envelope.Data) != "null" {
		if err := json.Unmarshal(envelope.Data, &data); err != nil {
			return parsedEvent{}, errInvalidEvent
		}
	}
	ev := parsedEvent{Name: name}
	if data == nil {
		return ev, nil
	}
	ev.Reference = str(data["reference"])
	ev.Customer = firstStr(str(data["customer_code"]), nested(data, "customer", "customer_code"))
	ev.Subscription = firstStr(str(data["subscription_code"]), str(data["subscription"]))
	ev.EmailToken = str(data["email_token"])
	ev.Invoice = firstStr(str(data["invoice_code"]), numStr(data["id"]))
	ev.InvoiceStatus = str(data["status"])
	if org := firstStr(nested(data, "metadata", "org_id"), str(data["org_id"])); org != "" {
		if id, err := uuid.Parse(org); err == nil {
			ev.OrgID = &id
		}
	}
	if amount, ok := int64Value(data["amount"]); ok {
		ev.Amount = &amount
	}
	if t, ok := timeValue(firstStr(str(data["paid_at"]), str(data["next_payment_date"]))); ok {
		if str(data["paid_at"]) != "" {
			ev.EventAt = &t
		}
		if str(data["next_payment_date"]) != "" {
			ev.PeriodEnd = &t
		}
	}
	if paid, ok := timeValue(str(data["paid_at"])); ok {
		ev.EventAt = &paid
	}
	if next, ok := timeValue(str(data["next_payment_date"])); ok {
		ev.PeriodEnd = &next
	}
	return ev, nil
}

func nested(data map[string]any, key, child string) string {
	obj, _ := data[key].(map[string]any)
	if obj == nil {
		return ""
	}
	return str(obj[child])
}

func str(value any) string {
	switch v := value.(type) {
	case string:
		return strings.TrimSpace(v)
	default:
		return ""
	}
}

func firstStr(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func numStr(value any) string {
	switch v := value.(type) {
	case float64:
		return strconv.FormatInt(int64(v), 10)
	case json.Number:
		return v.String()
	default:
		return ""
	}
}

func int64Value(value any) (int64, bool) {
	switch v := value.(type) {
	case float64:
		return int64(v), true
	case json.Number:
		n, err := v.Int64()
		return n, err == nil
	default:
		return 0, false
	}
}

func timeValue(value string) (time.Time, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, false
	}
	if t, err := time.Parse(time.RFC3339, value); err == nil {
		return t, true
	}
	return time.Time{}, false
}
