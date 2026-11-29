package authula

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/Authula/authula"
	authulaconfig "github.com/Authula/authula/config"
	coreerrors "github.com/Authula/authula/core/errors"
	corepw "github.com/Authula/authula/core/services"
	"github.com/Authula/authula/models"
	emailpassword "github.com/Authula/authula/plugins/email-password"
	emailtypes "github.com/Authula/authula/plugins/email-password/types"
	jwtplugin "github.com/Authula/authula/plugins/jwt"
	jwttypes "github.com/Authula/authula/plugins/jwt/types"
	"github.com/Authula/authula/plugins/session"
	"github.com/Authula/authula/plugins/totp"
	totptypes "github.com/Authula/authula/plugins/totp/types"
	coreservices "github.com/Authula/authula/services"
	"github.com/go-chi/chi/v5"
	"github.com/golang-jwt/jwt/v5"
	"github.com/salanium/syntropy/services/api/internal/identity"

	_ "github.com/lib/pq"
)

// OpenConfig is the guarded Authula process. Secret is standard Base64 of 32 bytes.
// Issuer and audience must differ from the Syntropy token issuer and audience.
type OpenConfig struct {
	DSN        string
	AppDSN     string
	Secret     string
	BaseURL    string
	BasePath   string
	Issuer     string
	Audience   string
	AccessTTL  time.Duration
	RefreshTTL time.Duration
}

// Instance is the in-process Authula client. It is not mounted on /v1.
type Instance struct {
	auth       *authula.Auth
	handler    http.Handler
	basePath   string
	mail       *mailBox
	secret     string
	accessTTL  time.Duration
	refreshTTL time.Duration
}

// Open constructs Authula against a database whose search_path is schema authula.
// A panic from the library becomes a returned error. The error text has no database URL.
func Open(ctx context.Context, cfg OpenConfig) (out *Instance, err error) {
	if err := GuardDSN(cfg.DSN, cfg.AppDSN); err != nil {
		return nil, err
	}
	if strings.TrimSpace(cfg.BaseURL) == "" || strings.TrimSpace(cfg.BasePath) == "" {
		return nil, errors.New("authula base url and base path are required")
	}
	if strings.TrimSpace(cfg.Issuer) == "" || strings.TrimSpace(cfg.Audience) == "" {
		return nil, errors.New("authula issuer and audience are required")
	}
	if err := checkSecret(cfg.Secret); err != nil {
		return nil, err
	}
	if err := ambientEnv(cfg); err != nil {
		return nil, err
	}
	dsn, err := withConnectTimeout(cfg.DSN)
	if err != nil {
		return nil, err
	}
	if err := GuardDSN(dsn, cfg.AppDSN); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := ensureSchema(ctx, dsn); err != nil {
		return nil, err
	}

	mail := newMailBox()
	logs := scrubLogger{secret: cfg.Secret}
	basePath := cfg.BasePath
	if !strings.HasPrefix(basePath, "/") {
		basePath = "/" + basePath
	}
	acfg := authulaconfig.NewConfig(
		authulaconfig.WithAppName("Syntropy"),
		authulaconfig.WithBaseURL(cfg.BaseURL),
		authulaconfig.WithBasePath(basePath),
		authulaconfig.WithSecret(cfg.Secret),
		authulaconfig.WithDatabase(models.DatabaseConfig{
			Provider:     "postgres",
			URL:          dsn,
			MaxOpenConns: 8,
			MaxIdleConns: 2,
		}),
		authulaconfig.WithLogger(models.LoggerConfig{Level: "warn", Logger: logs}),
	)
	acfg.RouteMappings = []models.RouteMapping{
		{
			Paths:   []string{"POST:/email-password/sign-in"},
			Plugins: []string{"totp.intercept", "jwt.respond_json"},
		},
		{
			Paths:   []string{"POST:/totp/verify", "POST:/totp/verify-backup-code"},
			Plugins: []string{"jwt.respond_json"},
		},
	}
	// A zero trusted-device duration is rewritten to 30 days by the library.
	// A negative duration expires immediately, so a trusted-device cookie cannot skip TOTP.
	plugins := []models.Plugin{
		emailpassword.New(emailtypes.EmailPasswordPluginConfig{
			Enabled:                  true,
			RequireEmailVerification: true,
			SendEmailOnSignUp:        true,
			AutoSignIn:               false,
			SendEmailVerification: func(params emailtypes.SendEmailVerificationParams, _ *models.RequestContext) error {
				mail.putVerify(params.User.Email, params.Token)
				return nil
			},
			SendPasswordResetEmail: func(emailtypes.SendPasswordResetEmailParams, *models.RequestContext) error {
				return nil
			},
		}),
		session.New(session.SessionPluginConfig{Enabled: true}),
		jwtplugin.New(jwttypes.JWTPluginConfig{
			Enabled:          true,
			Issuer:           cfg.Issuer,
			Audience:         cfg.Audience,
			ExpiresIn:        cfg.AccessTTL,
			RefreshExpiresIn: cfg.RefreshTTL,
		}),
		totp.New(totptypes.TOTPPluginConfig{
			Enabled:               true,
			TrustedDeviceDuration: -time.Second,
		}),
	}
	var instance *authula.Auth
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("authula start failed: %s", scrubSecret(fmt.Sprint(r), cfg.Secret))
			out = nil
		}
	}()
	instance = authula.New(&authula.AuthConfig{Config: acfg, Plugins: plugins})
	opened := &Instance{
		auth:       instance,
		handler:    instance.Handler(),
		basePath:   basePath,
		mail:       mail,
		secret:     cfg.Secret,
		accessTTL:  cfg.AccessTTL,
		refreshTTL: cfg.RefreshTTL,
	}
	if err := opened.confirmSchema(ctx, dsn); err != nil {
		_ = opened.Close()
		return nil, err
	}
	return opened, nil
}

// requestContext drops a parent chi route so Authula's mux builds its own.
// Staff login calls Authula while chi is still routing /v1/auth/login. chi
// reuses that route context and otherwise reports the Authula path as not found.
func requestContext(ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, chi.RouteCtxKey, (*chi.Context)(nil))
}

// Close releases the Authula database pool.
func (s *Instance) Close() error {
	if s == nil || s.auth == nil {
		return nil
	}
	_ = s.auth.ClosePlugins()
	db := s.auth.DB()
	if db == nil {
		return nil
	}
	if c, ok := db.(interface{ Close() error }); ok {
		return c.Close()
	}
	return nil
}

// SignIn checks an email and password with Authula. trust_device is not sent.
func (s *Instance) SignIn(ctx context.Context, email, password, totpCode string) (Tokens, error) {
	if s == nil || s.handler == nil {
		return Tokens{}, identity.ErrProviderUnavailable
	}
	res := s.post(ctx, s.basePath+"/email-password/sign-in", map[string]string{
		"email":    email,
		"password": password,
	}, nil)
	if res.err != nil {
		return Tokens{}, res.err
	}
	if err := downErr(res.status, res.message); err != nil {
		return Tokens{}, err
	}
	if res.totpRedirect {
		if strings.TrimSpace(totpCode) == "" {
			return Tokens{}, identity.ErrMFARequired
		}
		res = s.post(ctx, s.basePath+"/totp/verify", map[string]any{
			"code":         totpCode,
			"trust_device": false,
		}, res.cookies)
		if res.err != nil {
			return Tokens{}, res.err
		}
		if err := downErr(res.status, res.message); err != nil {
			return Tokens{}, err
		}
		if res.status == http.StatusUnauthorized {
			return Tokens{}, identity.ErrMFAInvalid
		}
	}
	if res.status == http.StatusUnauthorized {
		return Tokens{}, identity.ErrInvalidCredentials
	}
	if res.status != http.StatusOK || res.access == "" {
		return Tokens{}, identity.ErrInvalidCredentials
	}
	return s.tokensFrom(ctx, res.access, res.refresh, res.expires, email)
}

// Refresh rotates one Authula refresh token.
func (s *Instance) Refresh(ctx context.Context, refreshToken string) (Tokens, error) {
	if s == nil || s.handler == nil {
		return Tokens{}, identity.ErrProviderUnavailable
	}
	if strings.TrimSpace(refreshToken) == "" {
		return Tokens{}, identity.ErrInvalidRefresh
	}
	res := s.post(ctx, s.basePath+"/token/refresh", map[string]string{
		"refresh_token": refreshToken,
	}, nil)
	if res.err != nil {
		return Tokens{}, res.err
	}
	if err := downErr(res.status, res.message); err != nil {
		return Tokens{}, err
	}
	if res.status != http.StatusOK || res.access == "" {
		return Tokens{}, identity.ErrInvalidRefresh
	}
	return s.tokensFrom(ctx, res.access, res.refresh, res.expires, "")
}

// SignOut revokes the session named by a valid Authula refresh token.
func (s *Instance) SignOut(ctx context.Context, refreshToken string) error {
	if strings.TrimSpace(refreshToken) == "" {
		return nil
	}
	if s == nil || s.auth == nil || s.auth.Api == nil {
		return identity.ErrProviderUnavailable
	}
	claims, err := s.refreshClaims(ctx, refreshToken)
	if err != nil {
		return err
	}
	userID, _ := claims["user_id"].(string)
	sessionID, _ := claims["session_id"].(string)
	if userID == "" || sessionID == "" {
		return identity.ErrInvalidRefresh
	}
	if _, err := s.auth.Api.SignOut(ctx, userID, &sessionID, nil, boolPtr(false)); err != nil {
		if providerDown(err) || errors.Is(err, coreerrors.ErrProviderUnavailable) {
			return err
		}
		return identity.ErrInvalidRefresh
	}
	return nil
}

// ReplacePassword stores a new Argon2id password for an Authula subject.
// The plaintext is hashed inside Authula. A bcrypt hash is not copied.
func (s *Instance) ReplacePassword(ctx context.Context, subject, password string) error {
	return s.syncPassword(ctx, subject, strings.TrimSpace(password))
}

// EndSubject revokes every Authula session for the subject. The user row stays.
func (s *Instance) EndSubject(ctx context.Context, subject string) error {
	if s == nil || s.auth == nil || s.auth.Api == nil || strings.TrimSpace(subject) == "" {
		return identity.ErrProviderUnavailable
	}
	all := true
	_, err := s.auth.Api.SignOut(ctx, subject, nil, nil, &all)
	return endErr(err)
}

// EndSession revokes one Authula session. A missing session succeeds.
// The Authula user is not deleted.
func (s *Instance) EndSession(ctx context.Context, subject, sessionID string) error {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return nil
	}
	if s == nil || s.auth == nil || s.auth.Api == nil || strings.TrimSpace(subject) == "" {
		return identity.ErrProviderUnavailable
	}
	_, err := s.auth.Api.SignOut(ctx, subject, &sessionID, nil, boolPtr(false))
	return endErr(err)
}

func endErr(err error) error {
	if err == nil {
		return nil
	}
	if providerDown(err) || errors.Is(err, coreerrors.ErrProviderUnavailable) {
		return identity.ErrProviderUnavailable
	}
	return err
}

// Validate checks an EdDSA access token and the Authula session row behind it.
func (s *Instance) Validate(ctx context.Context, accessToken string) (Actor, error) {
	if s == nil || s.auth == nil {
		return Actor{}, identity.ErrProviderUnavailable
	}
	svc, ok := s.jwtService()
	if !ok {
		return Actor{}, identity.ErrProviderUnavailable
	}
	actor, err := svc.ValidateToken(ctx, accessToken)
	if err != nil {
		if providerDown(err) || errors.Is(err, coreerrors.ErrProviderUnavailable) {
			return Actor{}, err
		}
		return Actor{}, identity.ErrInvalidCredentials
	}
	if actor == nil || actor.ID == "" || actor.Type != models.ActorUser {
		return Actor{}, identity.ErrInvalidCredentials
	}
	sessionID, _ := actor.Claims["session_id"].(string)
	email, err := s.emailOf(ctx, actor.ID)
	if err != nil {
		return Actor{}, err
	}
	_, _, authTime, _ := claimsOf(accessToken)
	return Actor{
		Subject:   actor.ID,
		SessionID: sessionID,
		Email:     email,
		AuthTime:  authTime,
	}, nil
}

func (s *Instance) tokensFrom(ctx context.Context, access, refresh string, expires int, email string) (Tokens, error) {
	subject, sessionID, authTime, err := claimsOf(access)
	if err != nil || subject == "" {
		return Tokens{}, identity.ErrInvalidCredentials
	}
	if email == "" {
		found, err := s.emailOf(ctx, subject)
		if err != nil {
			return Tokens{}, err
		}
		email = found
	}
	if expires <= 0 && s.accessTTL > 0 {
		expires = int(s.accessTTL.Seconds())
	}
	return Tokens{
		AccessToken:  access,
		RefreshToken: refresh,
		ExpiresIn:    expires,
		Subject:      subject,
		SessionID:    sessionID,
		Email:        email,
		AuthTime:     authTime,
	}, nil
}

func (s *Instance) emailOf(ctx context.Context, userID string) (string, error) {
	if s == nil || s.auth == nil || s.auth.ServiceRegistry == nil || userID == "" {
		return "", nil
	}
	svc, ok := s.auth.ServiceRegistry.Get(models.ServiceUser.String()).(coreservices.UserService)
	if !ok || svc == nil {
		return "", nil
	}
	user, err := svc.GetByID(ctx, userID)
	if err != nil {
		if providerDown(err) || errors.Is(err, coreerrors.ErrProviderUnavailable) {
			return "", err
		}
		return "", nil
	}
	if user == nil {
		return "", nil
	}
	return user.Email, nil
}

func (s *Instance) jwtService() (interface {
	ValidateToken(ctx context.Context, token string) (*models.Actor, error)
}, bool) {
	if s == nil || s.auth == nil || s.auth.ServiceRegistry == nil {
		return nil, false
	}
	svc, ok := s.auth.ServiceRegistry.Get(models.ServiceJWT.String()).(interface {
		ValidateToken(ctx context.Context, token string) (*models.Actor, error)
	})
	return svc, ok && svc != nil
}

func (s *Instance) refreshClaims(ctx context.Context, refreshToken string) (map[string]any, error) {
	raw, ok := s.auth.ServiceRegistry.Get(models.ServiceJWT.String()).(interface {
		ValidateRefreshToken(ctx context.Context, token string) (map[string]any, error)
	})
	if !ok || raw == nil {
		return nil, identity.ErrProviderUnavailable
	}
	claims, err := raw.ValidateRefreshToken(ctx, refreshToken)
	if err != nil {
		if providerDown(err) || errors.Is(err, coreerrors.ErrProviderUnavailable) {
			return nil, err
		}
		return nil, identity.ErrInvalidRefresh
	}
	return claims, nil
}

type callResult struct {
	status       int
	access       string
	refresh      string
	expires      int
	message      string
	totpRedirect bool
	cookies      []*http.Cookie
	err          error
}

func (s *Instance) post(ctx context.Context, path string, payload any, cookies []*http.Cookie) (res callResult) {
	defer func() {
		if r := recover(); r != nil {
			res.err = fmt.Errorf("authula request failed: %s", scrubSecret(fmt.Sprint(r), s.secret))
		}
	}()
	raw, err := json.Marshal(payload)
	if err != nil {
		res.err = identity.ErrInvalidCredentials
		return res
	}
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw)).WithContext(requestContext(ctx))
	req.Header.Set("Content-Type", "application/json")
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	s.handler.ServeHTTP(rec, req)
	body, _ := io.ReadAll(rec.Body)
	var parsed struct {
		AccessToken  string  `json:"access_token"`
		RefreshToken string  `json:"refresh_token"`
		ExpiresIn    float64 `json:"expires_in"`
		Message      string  `json:"message"`
		TOTPRedirect bool    `json:"totp_redirect"`
	}
	_ = json.Unmarshal(body, &parsed)
	res.status = rec.Code
	res.access = parsed.AccessToken
	res.refresh = parsed.RefreshToken
	res.expires = int(parsed.ExpiresIn)
	res.message = parsed.Message
	res.totpRedirect = parsed.TOTPRedirect
	res.cookies = rec.Result().Cookies()
	return res
}

func downErr(status int, message string) error {
	if status == http.StatusServiceUnavailable || providerDown(errors.New(message)) || message == coreerrors.ErrProviderUnavailable.Error() {
		return identity.ErrProviderUnavailable
	}
	return nil
}

func claimsOf(access string) (subject, sessionID string, authTime time.Time, err error) {
	tok, _, err := jwt.NewParser().ParseUnverified(access, jwt.MapClaims{})
	if err != nil || tok == nil {
		return "", "", time.Time{}, identity.ErrInvalidCredentials
	}
	claims, _ := tok.Claims.(jwt.MapClaims)
	subject, _ = claims["user_id"].(string)
	if subject == "" {
		subject, _ = claims["sub"].(string)
	}
	sessionID, _ = claims["session_id"].(string)
	switch v := claims["iat"].(type) {
	case float64:
		authTime = time.Unix(int64(v), 0).UTC()
	}
	return subject, sessionID, authTime, nil
}

func ensureSchema(ctx context.Context, dsn string) error {
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return errors.New("authula schema setup failed")
	}
	defer db.Close()
	if err := db.PingContext(ctx); err != nil {
		return fmt.Errorf("authula database unreachable: %s", scrub(err.Error()))
	}
	if _, err := db.ExecContext(ctx, `CREATE SCHEMA IF NOT EXISTS authula`); err != nil {
		return fmt.Errorf("authula schema setup failed: %s", scrub(err.Error()))
	}
	return nil
}

func (s *Instance) confirmSchema(ctx context.Context, dsn string) error {
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return errors.New("authula schema check failed")
	}
	defer db.Close()
	var current, path string
	if err := db.QueryRowContext(ctx, `SELECT current_database()`).Scan(&current); err != nil {
		return fmt.Errorf("authula schema check failed: %s", scrub(err.Error()))
	}
	u, _ := url.Parse(dsn)
	if current != strings.TrimPrefix(u.Path, "/") {
		return errors.New("authula connected to a different database")
	}
	if err := db.QueryRowContext(ctx, `SHOW search_path`).Scan(&path); err != nil {
		return fmt.Errorf("authula schema check failed: %s", scrub(err.Error()))
	}
	if strings.Trim(strings.TrimSpace(path), `"`) != "authula" {
		return fmt.Errorf("authula search_path is %q", strings.TrimSpace(path))
	}
	var publicTables int
	if err := db.QueryRowContext(ctx, `
		SELECT count(*)
		FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'public' AND c.relkind = 'r'
		  AND c.relname IN ('users', 'sessions', 'jwks', 'accounts', 'verifications')`).Scan(&publicTables); err != nil {
		return fmt.Errorf("authula schema check failed: %s", scrub(err.Error()))
	}
	if publicTables != 0 {
		return errors.New("authula created tables in public")
	}
	var jwks int
	if err := db.QueryRowContext(ctx, `
		SELECT count(*)
		FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'authula' AND c.relkind = 'r' AND c.relname = 'jwks'`).Scan(&jwks); err != nil {
		return fmt.Errorf("authula schema check failed: %s", scrub(err.Error()))
	}
	if jwks != 1 {
		return errors.New("authula.jwks is missing")
	}
	return nil
}

func ambientEnv(cfg OpenConfig) error {
	if os.Getenv("AUTHULA_DATABASE_URL") != "" {
		return errors.New("AUTHULA_DATABASE_URL is set; use SYNTROPY_AUTHULA_DATABASE_URL")
	}
	if os.Getenv("AUTHULA_SECRETS") != "" {
		return errors.New("AUTHULA_SECRETS is set; use SYNTROPY_AUTHULA_SECRET")
	}
	if envSecret := os.Getenv("AUTHULA_SECRET"); envSecret != "" && envSecret != cfg.Secret {
		return errors.New("AUTHULA_SECRET does not match SYNTROPY_AUTHULA_SECRET")
	}
	if envBase := os.Getenv("AUTHULA_BASE_URL"); envBase != "" && envBase != cfg.BaseURL {
		return errors.New("AUTHULA_BASE_URL does not match the configured base URL")
	}
	return nil
}

func checkSecret(secret string) error {
	raw, err := base64.StdEncoding.Strict().DecodeString(strings.TrimSpace(secret))
	if err != nil || len(raw) != 32 {
		return errors.New("SYNTROPY_AUTHULA_SECRET must be standard base64 of 32 bytes")
	}
	return nil
}

func withConnectTimeout(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", errors.New("authula database url must be a postgres url")
	}
	q := u.Query()
	if q.Get("connect_timeout") == "" {
		q.Set("connect_timeout", "5")
		u.RawQuery = q.Encode()
	}
	return u.String(), nil
}

func boolPtr(v bool) *bool { return &v }

type scrubLogger struct{ secret string }

func (l scrubLogger) Debug(string, ...any) {}
func (l scrubLogger) Info(string, ...any)  {}
func (l scrubLogger) Warn(msg string, args ...any) {
	slog.Warn(scrubSecret(fmt.Sprint(append([]any{msg}, args...)...), l.secret))
}
func (l scrubLogger) Error(msg string, args ...any) {
	slog.Error(scrubSecret(fmt.Sprint(append([]any{msg}, args...)...), l.secret))
}

type mailBox struct {
	mu     sync.Mutex
	verify map[string]string
}

func newMailBox() *mailBox {
	return &mailBox{verify: map[string]string{}}
}

func (m *mailBox) putVerify(email, token string) {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.verify[strings.ToLower(email)] = token
}

func (m *mailBox) getVerify(email string) string {
	if m == nil {
		return ""
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.verify[strings.ToLower(email)]
}

func (s *Instance) waitVerify(email string, d time.Duration) (string, bool) {
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if token := s.mail.getVerify(email); token != "" {
			return token, true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return "", false
}

// EnsureAccount creates a verified Authula user for a password Syntropy has
// already accepted, and returns that user's subject. A repeat call keeps the
// same subject and stores this password.
func (s *Instance) EnsureAccount(ctx context.Context, email, password string) (string, error) {
	if s == nil || s.handler == nil || s.auth == nil {
		return "", identity.ErrProviderUnavailable
	}
	email = strings.ToLower(strings.TrimSpace(email))
	password = strings.TrimSpace(password)
	if email == "" || password == "" {
		return "", identity.ErrInvalidCredentials
	}
	id, code, err := s.signUp(ctx, email, email, password)
	if err != nil {
		slog.Warn("authula sign-up", "status", code)
	}
	if err == nil {
		if token, ok := s.waitVerify(email, 2*time.Second); ok {
			_, _ = s.verifyEmail(ctx, token)
		}
		if err := s.markVerified(ctx, id); err != nil {
			return "", err
		}
		return id, nil
	}
	if code >= 500 || code == 0 {
		return "", identity.ErrProviderUnavailable
	}
	existing, _, found := s.lookupAccount(ctx, email)
	if !found {
		return "", identity.ErrInvalidCredentials
	}
	if err := s.syncPassword(ctx, existing, password); err != nil {
		return "", err
	}
	if err := s.markVerified(ctx, existing); err != nil {
		return "", err
	}
	return existing, nil
}

func (s *Instance) lookupAccount(ctx context.Context, email string) (string, bool, bool) {
	if s == nil || s.auth == nil || s.auth.DB() == nil {
		return "", false, false
	}
	var row struct {
		ID            string `bun:"id"`
		EmailVerified bool   `bun:"email_verified"`
	}
	err := s.auth.DB().NewRaw(
		"SELECT id, email_verified FROM users WHERE lower(email) = lower(?)", email,
	).Scan(ctx, &row)
	if err != nil || row.ID == "" {
		return "", false, false
	}
	return row.ID, row.EmailVerified, true
}

func (s *Instance) markVerified(ctx context.Context, id string) error {
	if s == nil || s.auth == nil || s.auth.DB() == nil || id == "" {
		return identity.ErrProviderUnavailable
	}
	if _, err := s.auth.DB().NewRaw(
		"UPDATE users SET email_verified = TRUE WHERE id = ?", id,
	).Exec(ctx); err != nil {
		return identity.ErrProviderUnavailable
	}
	return nil
}

func (s *Instance) syncPassword(ctx context.Context, userID, password string) error {
	if s == nil || s.auth == nil || s.auth.DB() == nil || userID == "" {
		return identity.ErrProviderUnavailable
	}
	hash, err := corepw.NewArgon2PasswordService().Hash(password)
	if err != nil {
		return identity.ErrProviderUnavailable
	}
	res, err := s.auth.DB().NewRaw(
		"UPDATE accounts SET password = ?, updated_at = CURRENT_TIMESTAMP WHERE user_id = ? AND provider_id = 'email'",
		hash, userID,
	).Exec(ctx)
	if err != nil {
		return identity.ErrProviderUnavailable
	}
	n, err := res.RowsAffected()
	if err != nil || n == 0 {
		return identity.ErrProviderUnavailable
	}
	return nil
}

func (s *Instance) signUp(ctx context.Context, email, name, password string) (string, int, error) {
	raw, err := json.Marshal(map[string]string{"name": name, "email": email, "password": password})
	if err != nil {
		return "", 0, err
	}
	req := httptest.NewRequest(http.MethodPost, s.basePath+"/email-password/sign-up", bytes.NewReader(raw)).WithContext(requestContext(ctx))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	s.handler.ServeHTTP(rec, req)
	var body struct {
		User struct {
			ID string `json:"id"`
		} `json:"user"`
		Message string `json:"message"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if rec.Code >= 400 {
		return "", rec.Code, errors.New("authula sign-up failed")
	}
	if body.User.ID == "" {
		return "", rec.Code, errors.New("authula sign-up returned no subject")
	}
	return body.User.ID, rec.Code, nil
}

func (s *Instance) verifyEmail(ctx context.Context, token string) (int, error) {
	req := httptest.NewRequest(http.MethodGet, s.basePath+"/email-password/verify-email?token="+url.QueryEscape(token), nil).WithContext(requestContext(ctx))
	rec := httptest.NewRecorder()
	s.handler.ServeHTTP(rec, req)
	if rec.Code >= 400 {
		return rec.Code, errors.New("authula email verification failed")
	}
	return rec.Code, nil
}

var _ Client = (*Instance)(nil)

const phoneAccountProvider = "syntropy_phone"

type actorUsers interface {
	Create(ctx context.Context, name, email string, emailVerified bool, image *string, metadata map[string]any) (*models.User, error)
	GetByID(ctx context.Context, id string) (*models.User, error)
	GetByEmail(ctx context.Context, email string) (*models.User, error)
}

type actorAccounts interface {
	Create(ctx context.Context, userID, accountID, providerID string, password *string) (*models.Account, error)
	GetByUserIDAndProvider(ctx context.Context, userID, provider string) (*models.Account, error)
	Update(ctx context.Context, account *models.Account) (*models.Account, error)
}

type actorSessions interface {
	Create(ctx context.Context, userID, hashedToken string, ipAddress, userAgent *string, maxAge time.Duration) (*models.Session, error)
	GetByToken(ctx context.Context, hashedToken string) (*models.Session, error)
	GetByID(ctx context.Context, id string) (*models.Session, error)
	Delete(ctx context.Context, id string) error
	DeleteAllByUserID(ctx context.Context, userID string) error
}

type actorTokens interface {
	Generate() (string, error)
	Hash(token string) string
}

type actorJWT interface {
	GenerateUserToken(ctx context.Context, userID, sessionID string, extraClaims map[string]any) (*jwttypes.TokenPair, error)
}

type actorCore struct {
	users      actorUsers
	accounts   actorAccounts
	sessions   actorSessions
	tokens     actorTokens
	jwt        actorJWT
	passwords  coreservices.PasswordService
	handleKey  []byte
	accessTTL  time.Duration
	sessionTTL time.Duration
}

func (s *Instance) actors() (*actorCore, error) {
	if s == nil || s.auth == nil || s.auth.ServiceRegistry == nil {
		return nil, identity.ErrProviderUnavailable
	}
	registry := s.auth.ServiceRegistry
	users, usersOK := registry.Get(models.ServiceUser.String()).(actorUsers)
	accounts, accountsOK := registry.Get(models.ServiceAccount.String()).(actorAccounts)
	sessions, sessionsOK := registry.Get(models.ServiceSession.String()).(actorSessions)
	tokens, tokensOK := registry.Get(models.ServiceToken.String()).(actorTokens)
	jwtService, jwtOK := registry.Get(models.ServiceJWT.String()).(actorJWT)
	if !usersOK || !accountsOK || !sessionsOK || !tokensOK || !jwtOK || users == nil || accounts == nil || sessions == nil || tokens == nil || jwtService == nil {
		return nil, identity.ErrProviderUnavailable
	}
	return &actorCore{
		users: users, accounts: accounts, sessions: sessions, tokens: tokens, jwt: jwtService,
		passwords: corepw.NewArgon2PasswordService(), handleKey: []byte(s.secret),
		accessTTL: s.accessTTL, sessionTTL: s.refreshTTL,
	}, nil
}

// ProvisionActor creates or resolves the provider-local account. Only a caller
// that already verified a legacy credential may set migrate and replace its secret.
func (s *Instance) ProvisionActor(ctx context.Context, cmd identity.ActorCommand, migrate bool) (string, error) {
	core, err := s.actors()
	if err != nil {
		return "", err
	}
	return core.ProvisionActor(ctx, cmd, migrate)
}

func (s *Instance) CheckActor(ctx context.Context, cmd identity.ActorCommand) (string, error) {
	core, err := s.actors()
	if err != nil {
		return "", err
	}
	return core.CheckActor(ctx, cmd)
}

func (s *Instance) LoginActor(ctx context.Context, cmd identity.ActorCommand) (identity.ActorSession, error) {
	core, err := s.actors()
	if err != nil {
		return identity.ActorSession{}, err
	}
	return core.LoginActor(ctx, cmd)
}

func (s *Instance) ValidateActorCookie(ctx context.Context, raw string) (identity.ActorSession, error) {
	core, err := s.actors()
	if err != nil {
		return identity.ActorSession{}, err
	}
	return core.ValidateActorCookie(ctx, raw)
}

func (s *Instance) ReplaceActorSecret(ctx context.Context, cmd identity.ActorCommand) error {
	core, err := s.actors()
	if err != nil {
		return err
	}
	_, err = core.ProvisionActor(ctx, cmd, true)
	return err
}

func (s *Instance) RevokeActor(ctx context.Context, subject, sessionID string, all bool) error {
	core, err := s.actors()
	if err != nil {
		return err
	}
	return core.RevokeActor(ctx, subject, sessionID, all)
}

func (c *actorCore) ProvisionActor(ctx context.Context, cmd identity.ActorCommand, migrate bool) (string, error) {
	if c == nil || c.users == nil || c.accounts == nil || c.passwords == nil || cmd.Secret == "" {
		return "", identity.ErrInvalidCredentials
	}
	handle, err := actorHandle(c.handleKey, cmd.Kind, cmd.TenantID, cmd.Phone)
	if err != nil {
		return "", identity.ErrInvalidCredentials
	}
	user, err := c.users.GetByEmail(ctx, handle)
	if err != nil {
		return "", actorProviderError(err)
	}
	if user == nil {
		user, err = c.users.Create(ctx, "Syntropy "+string(cmd.Kind), handle, false, nil, actorMetadata(cmd))
		if err != nil {
			// A concurrent retry may have created the deterministic user first.
			user, err = c.users.GetByEmail(ctx, handle)
			if err != nil || user == nil {
				return "", identity.ErrProviderUnavailable
			}
		}
	}
	if user.ID == "" || !metadataMatches(user.Metadata, cmd) {
		return "", identity.ErrInvalidCredentials
	}
	account, err := c.accounts.GetByUserIDAndProvider(ctx, user.ID, phoneAccountProvider)
	if err != nil {
		return "", actorProviderError(err)
	}
	if account == nil {
		hash, err := c.passwords.Hash(cmd.Secret)
		if err != nil {
			return "", identity.ErrProviderUnavailable
		}
		account, err = c.accounts.Create(ctx, user.ID, handle, phoneAccountProvider, &hash)
		if err != nil {
			account, err = c.accounts.GetByUserIDAndProvider(ctx, user.ID, phoneAccountProvider)
			if err != nil || account == nil {
				return "", identity.ErrProviderUnavailable
			}
		}
	}
	if account == nil || account.AccountID != handle {
		return "", identity.ErrInvalidCredentials
	}
	if migrate {
		hash, err := c.passwords.Hash(cmd.Secret)
		if err != nil {
			return "", identity.ErrProviderUnavailable
		}
		account.Password = &hash
		if _, err := c.accounts.Update(ctx, account); err != nil {
			return "", actorProviderError(err)
		}
	}
	return user.ID, nil
}

func (c *actorCore) CheckActor(ctx context.Context, cmd identity.ActorCommand) (string, error) {
	if c == nil || c.users == nil || c.accounts == nil || c.passwords == nil || cmd.Secret == "" {
		return "", identity.ErrInvalidCredentials
	}
	handle, err := actorHandle(c.handleKey, cmd.Kind, cmd.TenantID, cmd.Phone)
	if err != nil {
		return "", identity.ErrInvalidCredentials
	}
	user, err := c.users.GetByEmail(ctx, handle)
	if err != nil {
		return "", actorProviderError(err)
	}
	if user == nil || !metadataMatches(user.Metadata, cmd) {
		return "", identity.ErrInvalidCredentials
	}
	account, err := c.accounts.GetByUserIDAndProvider(ctx, user.ID, phoneAccountProvider)
	if err != nil {
		return "", actorProviderError(err)
	}
	if account == nil || account.Password == nil || !c.passwords.Verify(cmd.Secret, *account.Password) {
		return "", identity.ErrInvalidCredentials
	}
	return user.ID, nil
}

func (c *actorCore) LoginActor(ctx context.Context, cmd identity.ActorCommand) (identity.ActorSession, error) {
	out := identity.ActorSession{Kind: cmd.Kind, TenantID: cmd.TenantID}
	subject, err := c.CheckActor(ctx, cmd)
	if err != nil {
		return out, err
	}
	if c.sessions == nil || c.tokens == nil {
		return out, identity.ErrProviderUnavailable
	}
	raw, err := c.tokens.Generate()
	if err != nil {
		return out, identity.ErrProviderUnavailable
	}
	session, err := c.sessions.Create(ctx, subject, c.tokens.Hash(raw), optionalString(cmd.IPAddress), actorSessionAgent(cmd.DeviceLabel, cmd.TenantID), c.sessionTTL)
	if err != nil {
		return out, actorProviderError(err)
	}
	if session == nil || session.ID == "" {
		return out, identity.ErrProviderUnavailable
	}
	out.Subject = subject
	out.SessionID = session.ID
	out.ExpiresAt = session.ExpiresAt
	if cmd.Kind == identity.ActorSubscriber {
		out.CookieToken = raw
		out.ExpiresIn = secondsUntil(session.ExpiresAt)
		return out, nil
	}
	if cmd.Kind != identity.ActorAgent || c.jwt == nil {
		_ = c.sessions.Delete(ctx, session.ID)
		return identity.ActorSession{}, identity.ErrInvalidCredentials
	}
	pair, err := c.jwt.GenerateUserToken(ctx, subject, session.ID, map[string]any{
		"syntropy_actor":  string(identity.ActorAgent),
		"organization_id": cmd.TenantID.String(),
	})
	if err != nil || pair == nil || pair.AccessToken == "" {
		_ = c.sessions.Delete(ctx, session.ID)
		return identity.ActorSession{}, actorProviderError(err)
	}
	// Custom core-service login does not run Authula's refresh-storage hook.
	// Agents retain their existing access-token-only contract.
	out.AccessToken = pair.AccessToken
	out.ExpiresIn = int(pair.ExpiresIn.Seconds())
	out.ExpiresAt = time.Now().Add(pair.ExpiresIn)
	return out, nil
}

func (c *actorCore) ValidateActorCookie(ctx context.Context, raw string) (identity.ActorSession, error) {
	if c == nil || c.sessions == nil || c.tokens == nil || c.users == nil || strings.TrimSpace(raw) == "" {
		return identity.ActorSession{}, identity.ErrInvalidCredentials
	}
	session, err := c.sessions.GetByToken(ctx, c.tokens.Hash(raw))
	if err != nil {
		return identity.ActorSession{}, actorProviderError(err)
	}
	if session == nil || session.ID == "" || !session.ExpiresAt.After(time.Now()) {
		return identity.ActorSession{}, identity.ErrInvalidCredentials
	}
	user, err := c.users.GetByID(ctx, session.UserID)
	if err != nil {
		return identity.ActorSession{}, actorProviderError(err)
	}
	if user == nil || user.ID != session.UserID {
		return identity.ActorSession{}, identity.ErrInvalidCredentials
	}
	kind, tenantID, err := metadataActor(user.Metadata)
	if err != nil || kind != identity.ActorSubscriber || !actorSessionTenant(session.UserAgent, tenantID) {
		return identity.ActorSession{}, identity.ErrInvalidCredentials
	}
	return identity.ActorSession{
		Subject: user.ID, Kind: kind, TenantID: tenantID, SessionID: session.ID,
		ExpiresAt: session.ExpiresAt, ExpiresIn: secondsUntil(session.ExpiresAt),
	}, nil
}

func (c *actorCore) RevokeActor(ctx context.Context, subject, sessionID string, all bool) error {
	if c == nil || c.sessions == nil || strings.TrimSpace(subject) == "" {
		return identity.ErrProviderUnavailable
	}
	if all {
		return actorProviderError(c.sessions.DeleteAllByUserID(ctx, subject))
	}
	if strings.TrimSpace(sessionID) == "" {
		return nil
	}
	session, err := c.sessions.GetByID(ctx, sessionID)
	if err != nil {
		return actorProviderError(err)
	}
	if session == nil {
		return nil
	}
	if session.UserID != subject {
		return identity.ErrInvalidCredentials
	}
	return actorProviderError(c.sessions.Delete(ctx, sessionID))
}

func actorHandle(key []byte, kind identity.ActorKind, tenantID uuid.UUID, phone string) (string, error) {
	phone = strings.TrimSpace(phone)
	if len(key) == 0 || tenantID == uuid.Nil || phone == "" || (kind != identity.ActorSubscriber && kind != identity.ActorAgent) {
		return "", identity.ErrInvalidCredentials
	}
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte("syntropy-actor-v1\x00" + string(kind) + "\x00" + tenantID.String() + "\x00" + phone))
	return "actor-" + hex.EncodeToString(mac.Sum(nil)) + "@actors.syntropy.invalid", nil
}

func actorMetadata(cmd identity.ActorCommand) map[string]any {
	metadata := map[string]any{
		"syntropy_actor":  string(cmd.Kind),
		"organization_id": cmd.TenantID.String(),
	}
	if cmd.ActorID != uuid.Nil {
		metadata["syntropy_actor_id"] = cmd.ActorID.String()
	}
	return metadata
}

func metadataMatches(metadata map[string]any, cmd identity.ActorCommand) bool {
	kind, tenantID, err := metadataActor(metadata)
	if err != nil || kind != cmd.Kind || tenantID != cmd.TenantID {
		return false
	}
	if cmd.ActorID != uuid.Nil {
		actorID, _ := metadata["syntropy_actor_id"].(string)
		if actorID != "" && actorID != cmd.ActorID.String() {
			return false
		}
	}
	return true
}

func metadataActor(metadata map[string]any) (identity.ActorKind, uuid.UUID, error) {
	kindValue, _ := metadata["syntropy_actor"].(string)
	tenantValue, _ := metadata["organization_id"].(string)
	kind := identity.ActorKind(kindValue)
	tenantID, err := uuid.Parse(tenantValue)
	if err != nil || tenantID == uuid.Nil || (kind != identity.ActorSubscriber && kind != identity.ActorAgent) {
		return "", uuid.Nil, identity.ErrInvalidCredentials
	}
	return kind, tenantID, nil
}

func actorSessionAgent(label string, tenant uuid.UUID) *string {
	value := strings.TrimSpace(label) + "\x00syntropy-tenant:" + tenant.String()
	return &value
}

func actorSessionTenant(agent *string, tenant uuid.UUID) bool {
	if agent == nil || tenant == uuid.Nil {
		return false
	}
	return strings.HasSuffix(*agent, "\x00syntropy-tenant:"+tenant.String())
}

func actorProviderError(err error) error {
	if err == nil {
		return nil
	}
	if providerDown(err) || errors.Is(err, coreerrors.ErrProviderUnavailable) {
		return identity.ErrProviderUnavailable
	}
	return identity.ErrProviderUnavailable
}

func optionalString(value string) *string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	return &value
}

func secondsUntil(expiresAt time.Time) int {
	seconds := int(time.Until(expiresAt).Seconds())
	if seconds < 0 {
		return 0
	}
	return seconds
}

var _ identity.ActorProvider = (*Instance)(nil)
