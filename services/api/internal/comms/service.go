package comms

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/kms"
)

// Service sends notifications (Termii/WhatsApp/Telegram) — mock-friendly.
type Service struct {
	pool *pgxpool.Pool
	kms  kms.Provider
	mock bool
}

// NewService constructs comms Service. mock=true never hits external networks.
func NewService(pool *pgxpool.Pool, provider kms.Provider, mock bool) *Service {
	return &Service{pool: pool, kms: provider, mock: mock}
}

// SendSMS queues log + mock/real Termii send (HP-20). Live when mock=false and
// SYNTROPY_TERMII_API_KEY / SYNTROPY_TERMII_SENDER_ID are set.
func (s *Service) SendSMS(ctx context.Context, orgID uuid.UUID, phone, eventType, body string) error {
	status := "sent"
	ref := "mock_sms_" + randomHex(6)
	var errMsg *string
	if !s.mock {
		ref, status, errMsg = s.sendTermii(ctx, phone, body)
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO notification_logs (org_id, channel, recipient, event_type, status, provider_ref, error_message)
		VALUES ($1, 'sms_termii', $2, $3, $4, $5, $6)
	`, orgID, phone, eventType, status, ref, errMsg)
	if err != nil {
		return err
	}
	slog.Info("sms", "org_id", orgID, "phone", phone, "event", eventType, "status", status, "body_len", len(body), "component", "comms")
	return nil
}

// sendTermii posts one SMS via Termii (Nigeria-friendly DND-aware provider).
// Errors are returned as (ref, status, message) — delivery failures must log,
// never panic the caller (notifications are best-effort).
func (s *Service) sendTermii(ctx context.Context, phone, body string) (string, string, *string) {
	key := os.Getenv("SYNTROPY_TERMII_API_KEY")
	sender := os.Getenv("SYNTROPY_TERMII_SENDER_ID")
	if key == "" || sender == "" {
		return "termii_", "failed", strPtr("termii keys not configured (SYNTROPY_TERMII_API_KEY / SYNTROPY_TERMII_SENDER_ID)")
	}
	payload := map[string]string{
		"to":      phone,
		"from":    sender,
		"sms":     body,
		"type":    "plain",
		"channel": "generic",
		"api_key": key,
	}
	buf, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.ng.termii.com/api/sms/send", bytes.NewReader(buf))
	if err != nil {
		return "termii_", "failed", strPtr("build request: " + err.Error())
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return "termii_", "failed", strPtr("post: " + err.Error())
	}
	defer resp.Body.Close()
	var out struct {
		MessageID string `json:"message_id"`
		Message   string `json:"message"`
		Status    string `json:"status"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 16<<10)).Decode(&out)
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		ref := out.MessageID
		if ref == "" {
			ref = "termii_" + randomHex(6)
		}
		return ref, "sent", nil
	}
	msg := out.Message
	if msg == "" {
		msg = fmt.Sprintf("termii http %d", resp.StatusCode)
	}
	return "termii_", "failed", &msg
}

func strPtr(s string) *string { return &s }

// SendWhatsApp logs template receipt (mock).
func (s *Service) SendWhatsApp(ctx context.Context, orgID uuid.UUID, phone, eventType string) error {
	status := "sent"
	ref := "mock_wa_" + randomHex(6)
	_, err := s.pool.Exec(ctx, `
		INSERT INTO notification_logs (org_id, channel, recipient, event_type, status, provider_ref)
		VALUES ($1, 'whatsapp', $2, $3, $4, $5)
	`, orgID, phone, eventType, status, ref)
	return err
}

// SendTelegram logs admin alert (mock).
func (s *Service) SendTelegram(ctx context.Context, orgID uuid.UUID, chatID, eventType, text string) error {
	status := "sent"
	ref := "mock_tg_" + randomHex(6)
	_, err := s.pool.Exec(ctx, `
		INSERT INTO notification_logs (org_id, channel, recipient, event_type, status, provider_ref)
		VALUES ($1, 'telegram', $2, $3, $4, $5)
	`, orgID, chatID, eventType, status, ref)
	if err != nil {
		return err
	}
	slog.Info("telegram", "org_id", orgID, "chat", chatID, "event", eventType, "text", text, "component", "comms")
	return nil
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// ReceiptBody builds SMS receipt text.
func ReceiptBody(amountKobo int64, ref string) string {
	return fmt.Sprintf("Syntropy: Payment received ₦%.2f. Ref %s. Order in the network.", float64(amountKobo)/100, ref)
}
