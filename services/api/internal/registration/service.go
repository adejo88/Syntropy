package registration

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// VerifyTokenTTL is how long the email confirmation link works. NIST SP
// 800-63B caps emailed links at 24 hours.
const VerifyTokenTTL = 24 * time.Hour

// ErrInvalidToken covers unknown, used and expired links with one answer.
var ErrInvalidToken = errors.New("registration: invalid or expired link")

// Store is the database seam for the handler tests.
type Store interface {
	Submit(ctx context.Context, app Application, ipHash []byte) (string, error)
	Verify(ctx context.Context, rawToken string) error
}

// Service writes applications through the definer functions in 000082.
type Service struct {
	pool         *pgxpool.Pool
	appBase      string
	emailEnabled bool
}

// NewService builds the service. appBase is the tenant web origin used for
// links; emailEnabled is platformmail.Enabled.
func NewService(pool *pgxpool.Pool, appBase string, emailEnabled bool) *Service {
	return &Service{pool: pool, appBase: strings.TrimRight(appBase, "/"), emailEnabled: emailEnabled}
}

// EmailEnabled reports whether applicants get a confirmation link.
func (s *Service) EmailEnabled() bool { return s.emailEnabled }

func newToken() (string, []byte, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", nil, err
	}
	raw := base64.RawURLEncoding.EncodeToString(b)
	return raw, HashToken(raw), nil
}

// HashToken is the stored form of a confirmation token.
func HashToken(raw string) []byte {
	sum := sha256.Sum256([]byte(raw))
	return sum[:]
}

func (s *Service) base() string {
	if s.appBase == "" {
		return "http://localhost"
	}
	return s.appBase
}

// Submit stores or refreshes an application. The outcome is for logs and
// tests only; the API answers every outcome the same way.
func (s *Service) Submit(ctx context.Context, app Application, ipHash []byte) (string, error) {
	doc, err := json.Marshal(app)
	if err != nil {
		return "", err
	}
	var (
		tokenHash             []byte
		expires               *time.Time
		vSubj, vBody          *string
		existsSubj, existsBod *string
	)
	if s.emailEnabled {
		raw, hash, err := newToken()
		if err != nil {
			return "", err
		}
		exp := time.Now().UTC().Add(VerifyTokenTTL)
		tokenHash, expires = hash, &exp
		subj, body := VerifyEmail(s.base()+"/register/verify?t="+raw, exp)
		vSubj, vBody = &subj, &body
		es, eb := AccountExistsEmail(s.base() + "/login")
		existsSubj, existsBod = &es, &eb
	}
	var outcome string
	err = s.pool.QueryRow(ctx, `SELECT syntropy_registration_submit($1, $2, $3, $4, $5, $6, $7, $8)`,
		doc, ipHash, tokenHash, expires, vSubj, vBody, existsSubj, existsBod).Scan(&outcome)
	return outcome, err
}

// Verify confirms the applicant's email and moves the application to review.
func (s *Service) Verify(ctx context.Context, rawToken string) error {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" || len(rawToken) > 128 {
		return ErrInvalidToken
	}
	hash := HashToken(rawToken)
	var subj, body *string
	if s.emailEnabled {
		sb, bd := ReceivedEmail()
		subj, body = &sb, &bd
	}
	var outcome string
	if err := s.pool.QueryRow(ctx, `SELECT syntropy_registration_verify($1, $2, $3)`, hash, subj, body).Scan(&outcome); err != nil {
		return err
	}
	if outcome != "ok" {
		return ErrInvalidToken
	}
	return nil
}
