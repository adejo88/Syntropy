// Package platformmail sends platform transactional email (owner invites,
// password resets) from the platform_emails queue through Resend (FR-66).
// It runs in syntropy_worker. The API key comes from RESEND_API_KEY and is
// never logged. A sent message's body is cleared so a one-time link is not
// kept at rest.
package platformmail

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// MaxAttempts before a message is marked failed.
const MaxAttempts = 6

// Message is one email to send.
type Message struct {
	ID      uuid.UUID
	To      string
	Subject string
	Text    string
}

// Sender delivers one message and returns the provider id.
type Sender interface {
	Send(ctx context.Context, m Message) (string, error)
}

// ErrPermanent marks a provider error that retrying will not fix.
var ErrPermanent = errors.New("platformmail: permanent provider error")

// Resend is the Resend HTTP API client.
type Resend struct {
	APIKey  string
	From    string
	BaseURL string
	Client  *http.Client
}

// Send posts one email. The row id is the idempotency key, so a retry after
// a crash does not send twice.
func (r *Resend) Send(ctx context.Context, m Message) (string, error) {
	base := r.BaseURL
	if base == "" {
		base = "https://api.resend.com"
	}
	client := r.Client
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	payload, _ := json.Marshal(map[string]any{
		"from":    r.From,
		"to":      []string{m.To},
		"subject": m.Subject,
		"text":    m.Text,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(base, "/")+"/emails", bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+r.APIKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "platform-email-"+m.ID.String())
	res, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("resend: request failed")
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		var out struct {
			ID string `json:"id"`
		}
		_ = json.Unmarshal(body, &out)
		return out.ID, nil
	}
	var e struct {
		Name    string `json:"name"`
		Message string `json:"message"`
	}
	_ = json.Unmarshal(body, &e)
	msg := fmt.Sprintf("resend: %d %s", res.StatusCode, e.Name)
	if res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500 {
		return "", errors.New(msg)
	}
	return "", fmt.Errorf("%w: %s", ErrPermanent, msg)
}

// Runner drains the queue.
type Runner struct {
	pool     *pgxpool.Pool
	sender   Sender
	interval time.Duration
	now      func() time.Time
}

// NewRunner builds a runner. Interval defaults to 15 s.
func NewRunner(pool *pgxpool.Pool, sender Sender) *Runner {
	return &Runner{pool: pool, sender: sender, interval: 15 * time.Second, now: time.Now}
}

// Enabled is the single "email is on" check shared by the api (which decides
// whether to queue mail or show a link) and the worker (which sends). Both
// RESEND_API_KEY and SYNTROPY_EMAIL_FROM must be set; with only the key the api
// used to hide invite links while the worker refused to start.
func Enabled(getenv func(string) string) bool {
	_, reason := FromEnv(getenv)
	return reason == ""
}

// FromEnv returns a Resend sender, or nil and a reason when mail is off.
func FromEnv(getenv func(string) string) (Sender, string) {
	key := strings.TrimSpace(getenv("RESEND_API_KEY"))
	if key == "" {
		return nil, "RESEND_API_KEY is not set; console shows links instead"
	}
	from := strings.TrimSpace(getenv("SYNTROPY_EMAIL_FROM"))
	if from == "" {
		return nil, "SYNTROPY_EMAIL_FROM is not set"
	}
	return &Resend{APIKey: key, From: from, BaseURL: getenv("SYNTROPY_RESEND_BASE_URL")}, ""
}

// Run loops until ctx ends.
func (r *Runner) Run(ctx context.Context) {
	t := time.NewTicker(r.interval)
	defer t.Stop()
	for {
		if n, err := r.Tick(ctx); err != nil {
			slog.Warn("platform email tick", "error", err)
		} else if n > 0 {
			slog.Info("platform email tick", "processed", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Backoff is the wait after the given attempt number.
func Backoff(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	d := time.Minute << (attempt - 1)
	if d > 2*time.Hour {
		d = 2 * time.Hour
	}
	return d
}

// Tick claims due messages and sends them. It returns how many it handled.
func (r *Runner) Tick(ctx context.Context) (int, error) {
	// A row left in sending by a crash goes back to the queue; the
	// idempotency key stops a double send.
	if _, err := r.pool.Exec(ctx, `
		UPDATE platform_emails SET status = 'queued'
		WHERE status = 'sending' AND next_attempt_at < now() - interval '10 minutes'`); err != nil {
		return 0, err
	}
	rows, err := r.pool.Query(ctx, `
		UPDATE platform_emails e SET status = 'sending', attempts = e.attempts + 1, next_attempt_at = now()
		WHERE e.id IN (
			SELECT id FROM platform_emails
			WHERE status = 'queued' AND next_attempt_at <= now() AND body_text IS NOT NULL
			ORDER BY next_attempt_at LIMIT 10 FOR UPDATE SKIP LOCKED)
		RETURNING e.id, e.to_email, e.subject, e.body_text, e.attempts`)
	if err != nil {
		return 0, err
	}
	type claimed struct {
		Message
		attempts int
	}
	var batch []claimed
	for rows.Next() {
		var c claimed
		if err := rows.Scan(&c.ID, &c.To, &c.Subject, &c.Text, &c.attempts); err != nil {
			rows.Close()
			return 0, err
		}
		batch = append(batch, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	for _, c := range batch {
		id, err := r.sender.Send(ctx, c.Message)
		switch {
		case err == nil:
			_, uerr := r.pool.Exec(ctx, `
				UPDATE platform_emails SET status = 'sent', body_text = NULL, provider_id = $2, sent_at = now(), last_error = NULL
				WHERE id = $1`, c.ID, id)
			if uerr != nil {
				return 0, uerr
			}
			_, _ = r.pool.Exec(ctx, `SELECT syntropy_platform_email_outcome($1, true, NULL)`, c.ID)
		case errors.Is(err, ErrPermanent) || c.attempts >= MaxAttempts:
			_, uerr := r.pool.Exec(ctx, `
				UPDATE platform_emails SET status = 'failed', body_text = NULL, last_error = $2 WHERE id = $1`, c.ID, err.Error())
			if uerr != nil {
				return 0, uerr
			}
			_, _ = r.pool.Exec(ctx, `SELECT syntropy_platform_email_outcome($1, false, $2)`, c.ID, err.Error())
		default:
			_, uerr := r.pool.Exec(ctx, `
				UPDATE platform_emails SET status = 'queued', last_error = $2, next_attempt_at = now() + $3::interval WHERE id = $1`,
				c.ID, err.Error(), fmt.Sprintf("%d seconds", int(Backoff(c.attempts).Seconds())))
			if uerr != nil {
				return 0, uerr
			}
		}
	}
	return len(batch), nil
}
