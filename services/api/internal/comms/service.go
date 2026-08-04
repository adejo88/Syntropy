package comms

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"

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

// SendSMS queues log + mock/real Termii DND send.
func (s *Service) SendSMS(ctx context.Context, orgID uuid.UUID, phone, eventType, body string) error {
	status := "sent"
	ref := "mock_sms_" + randomHex(6)
	var errMsg *string
	if !s.mock {
		// Real Termii path deferred: still log as failed without keys
		status = "failed"
		m := "termii live not configured in this build; use mock"
		errMsg = &m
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
