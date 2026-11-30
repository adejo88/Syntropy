package onboard

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/kms"
	"github.com/salanium/syntropy/services/api/internal/orgs"
)

var (
	ErrNotFound     = errors.New("not found")
	ErrInvalidInput = errors.New("invalid input")
	ErrConflict     = errors.New("conflict")
	ErrNotReady     = errors.New("not ready")
	ErrUsed         = errors.New("already completed")
)

// Step is one checklist item in the provision UI.
type Step struct {
	ID         string     `json:"id"`
	Label      string     `json:"label"`
	Status     string     `json:"status"` // pending|running|ok|failed
	Detail     string     `json:"detail,omitempty"`
	StartedAt  *time.Time `json:"started_at,omitempty"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
}

// Job is org workspace setup progress (DB-only; edge is pre-deployed on VPS).
type Job struct {
	ID           uuid.UUID  `json:"id"`
	OrgID        uuid.UUID  `json:"org_id"`
	OwnerUserID  *uuid.UUID `json:"owner_user_id,omitempty"`
	Status       string     `json:"status"`
	Steps        []Step     `json:"steps"`
	Percent      int        `json:"percent"`
	ErrorMessage *string    `json:"error_message,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	FinishedAt   *time.Time `json:"finished_at,omitempty"`
}

// NetworkProfile is org edge inventory for router bootstrap (from platform env).
type NetworkProfile struct {
	OrgID           uuid.UUID  `json:"org_id"`
	Status          string     `json:"status"`
	WGEndpointHost  *string    `json:"wg_endpoint_host,omitempty"`
	WGEndpointPort  int        `json:"wg_endpoint_port"`
	WGHubPublicKey  *string    `json:"wg_hub_public_key,omitempty"`
	WGSubnet        *string    `json:"wg_subnet,omitempty"`
	RadiusHost      *string    `json:"radius_host,omitempty"`
	RadiusAuthPort  int        `json:"radius_auth_port"`
	RadiusAcctPort  int        `json:"radius_acct_port"`
	HubAgentBaseURL string     `json:"hub_agent_base_url"`
	ProvisionedAt   *time.Time `json:"provisioned_at,omitempty"`
	LastError       *string    `json:"last_error,omitempty"`
}

// CreateRequest is Get Started form payload.
type CreateRequest struct {
	OwnerName string `json:"owner_name"`
	Email     string `json:"email"`
	Phone     string `json:"phone"`
	Password  string `json:"password"`
	OrgName   string `json:"org_name"`
	Country   string `json:"country"`
	Currency  string `json:"currency"`
	Location  string `json:"location"`
	FirstSite string `json:"first_site_name"`
	PlanCode  string `json:"plan_code,omitempty"`
}

// Plan is a public catalog tier for onboarding.
type Plan struct {
	ID         uuid.UUID `json:"id"`
	Code       string    `json:"code"`
	Name       string    `json:"name"`
	Interval   string    `json:"interval"`
	AmountKobo int64     `json:"amount_kobo"`
	Currency   string    `json:"currency"`
	MaxSites   int       `json:"max_sites"`
	MaxRouters int       `json:"max_routers"`
	TrialDays  int       `json:"trial_days"`
	Features   []string  `json:"features"`
}

// CreateResult is returned after org create + workspace job.
type CreateResult struct {
	JobID         uuid.UUID `json:"job_id"`
	CompleteToken string    `json:"complete_token,omitempty"`
	OrgID         uuid.UUID `json:"org_id"`
	OrgName       string    `json:"org_name"`
	Email         string    `json:"email"`
}

// EdgeConfig is pre-deployed platform edge endpoints (from VPS env).
// Edge Docker + host WireGuard are NOT started by this service.
type EdgeConfig struct {
	PublicHost     string
	WGEndpoint     string
	WGHubPublicKey string
	WGSubnet       string
	RadiusHost     string
	RadiusAuthPort int
	RadiusAcctPort int
	HubAgentURL    string
	HubAgentToken  string
	// RequireComplete: if true, job fails when platform edge env incomplete
	RequireComplete bool
}

// Service runs org workspace setup (DB + inventory only).
type Service struct {
	pool   *pgxpool.Pool
	kms    kms.Provider
	orgs   *orgs.Service
	auth   *auth.Service
	edge   EdgeConfig
	httpCl *http.Client
}

// NewService constructs onboard Service.
func NewService(pool *pgxpool.Pool, k kms.Provider, o *orgs.Service, a *auth.Service, edge EdgeConfig) *Service {
	if edge.WGSubnet == "" {
		edge.WGSubnet = "10.66.0.0/24"
	}
	if edge.RadiusAuthPort == 0 {
		edge.RadiusAuthPort = 1812
	}
	if edge.RadiusAcctPort == 0 {
		edge.RadiusAcctPort = 1813
	}
	if edge.HubAgentURL == "" {
		edge.HubAgentURL = "http://127.0.0.1:8090"
	}
	if edge.PublicHost == "" {
		edge.PublicHost = "127.0.0.1"
	}
	return &Service{
		pool: pool, kms: k, orgs: o, auth: a, edge: edge,
		httpCl: &http.Client{Timeout: 3 * time.Second},
	}
}

func defaultSteps() []Step {
	return []Step{
		{ID: "org", Label: "Creating your organization", Status: "pending"},
		{ID: "radius_secret", Label: "Sealing RADIUS credentials", Status: "pending"},
		{ID: "inventory", Label: "Recording network profile for routers", Status: "pending"},
		{ID: "ready", Label: "Workspace ready", Status: "pending"},
	}
}

// CreateOrganization creates tenant + fast workspace job (no Docker, no host install).
func (s *Service) CreateOrganization(ctx context.Context, req CreateRequest) (CreateResult, error) {
	req.Email = strings.TrimSpace(strings.ToLower(req.Email))
	req.OrgName = strings.TrimSpace(req.OrgName)
	req.OwnerName = strings.TrimSpace(req.OwnerName)
	if req.Email == "" || req.OrgName == "" || len(req.Password) < 10 {
		return CreateResult{}, fmt.Errorf("%w: org_name, email, and password (min 10) required", ErrInvalidInput)
	}

	org, err := s.orgs.Create(ctx, orgs.CreateOrgRequest{
		Name:          req.OrgName,
		OwnerEmail:    req.Email,
		OwnerPassword: req.Password,
		OwnerName:     req.OwnerName,
		PlanCode:      req.PlanCode,
	})
	if err != nil {
		if errors.Is(err, orgs.ErrConflict) {
			return CreateResult{}, ErrConflict
		}
		if errors.Is(err, orgs.ErrInvalidInput) {
			return CreateResult{}, ErrInvalidInput
		}
		return CreateResult{}, err
	}
	ctx = auth.WithResolvedOrg(ctx, org.ID)

	// Bind the new org to context so subsequent provisioning queries (sites, jobs, profiles) satisfy RLS
	ctx = auth.WithResolvedOrg(ctx, org.ID)

	if name := strings.TrimSpace(req.FirstSite); name != "" {
		_, _ = s.pool.Exec(ctx, `
			INSERT INTO sites (org_id, name, timezone)
			SELECT $1, $2, 'Africa/Lagos'
			WHERE NOT EXISTS (SELECT 1 FROM sites WHERE org_id = $1 AND name = $2)
		`, org.ID, name)
	}

	var ownerID uuid.UUID
	_ = s.pool.QueryRow(ctx, `SELECT id FROM users WHERE email = $1`, req.Email).Scan(&ownerID)

	steps := defaultSteps()
	now := time.Now().UTC()
	steps[0].Status = "ok"
	steps[0].Detail = "Organization and owner account created"
	steps[0].FinishedAt = &now
	stepsJSON, _ := json.Marshal(steps)

	jobID := uuid.New()
	rawTok, tokHash, err := newCompleteToken()
	if err != nil {
		return CreateResult{}, err
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO org_provision_jobs (id, org_id, owner_user_id, status, steps, percent, complete_token_hash)
		VALUES ($1, $2, $3, 'queued', $4::jsonb, 25, $5)
	`, jobID, org.ID, ownerID, string(stepsJSON), tokHash)
	if err != nil {
		// Column may not exist until migration 000019 — fall back so signup still works.
		_, err = s.pool.Exec(ctx, `
			INSERT INTO org_provision_jobs (id, org_id, owner_user_id, status, steps, percent)
			VALUES ($1, $2, $3, 'queued', $4::jsonb, 25)
		`, jobID, org.ID, ownerID, string(stepsJSON))
		if err != nil {
			return CreateResult{}, err
		}
		_, _ = s.pool.Exec(ctx, `UPDATE org_provision_jobs SET complete_token_hash = $2 WHERE id = $1`, jobID, tokHash)
	}
	_, _ = s.pool.Exec(ctx, `
		INSERT INTO org_network_profiles (org_id, status) VALUES ($1, 'provisioning')
		ON CONFLICT (org_id) DO UPDATE SET status = 'provisioning', updated_at = NOW()
	`, org.ID)

	// Fast path: complete workspace setup synchronously (DB-only; no docker).
	if err := s.finishWorkspace(ctx, jobID, org.ID); err != nil {
		slog.Error("workspace setup", "job", jobID, "error", err)
		// job marked failed inside finishWorkspace
	}

	return CreateResult{JobID: jobID, CompleteToken: rawTok, OrgID: org.ID, OrgName: org.Name, Email: req.Email}, nil
}

func (s *Service) finishWorkspace(ctx context.Context, jobID, orgID uuid.UUID) error {
	_, _ = s.pool.Exec(ctx, `UPDATE org_provision_jobs SET status = 'running' WHERE id = $1`, jobID)

	// radius secret (created by orgs.Create)
	s.setStep(ctx, jobID, "radius_secret", "running", "Confirming sealed RADIUS secret")
	var hasSecret bool
	_ = s.pool.QueryRow(ctx, `
		SELECT radius_secret_ciphertext IS NOT NULL AND length(radius_secret_ciphertext) > 0
		FROM organizations WHERE id = $1
	`, orgID).Scan(&hasSecret)
	if !hasSecret {
		return s.failJob(ctx, jobID, orgID, "radius_secret", "organization RADIUS secret missing")
	}
	s.setStep(ctx, jobID, "radius_secret", "ok", "RADIUS secret sealed with KMS")
	s.setPercent(ctx, jobID, 50)

	// inventory from pre-deployed platform edge env
	s.setStep(ctx, jobID, "inventory", "running", "Writing network profile from platform edge config")
	ready, detail, err := s.writeNetworkProfile(ctx, orgID)
	if err != nil {
		return s.failJob(ctx, jobID, orgID, "inventory", err.Error())
	}
	if !ready {
		if s.edge.RequireComplete {
			return s.failJob(ctx, jobID, orgID, "inventory", detail)
		}
		s.setStep(ctx, jobID, "inventory", "ok", detail+" (profile pending — run VPS deploy with WG/RADIUS env)")
		_, _ = s.pool.Exec(ctx, `
			UPDATE org_network_profiles SET status = 'pending', last_error = $2, updated_at = NOW() WHERE org_id = $1
		`, orgID, detail)
	} else {
		s.setStep(ctx, jobID, "inventory", "ok", detail)
		_, _ = s.pool.Exec(ctx, `
			UPDATE org_network_profiles SET status = 'ready', provisioned_at = NOW(), last_error = NULL, updated_at = NOW()
			WHERE org_id = $1
		`, orgID)
	}
	s.setPercent(ctx, jobID, 85)

	// Optional diagnostic ping of hub-agent (never required for org create)
	if err := s.checkHubAgent(ctx); err != nil {
		slog.Info("hub-agent not reachable at org create (edge pre-deploy may still be starting)", "error", err)
	}

	s.setStep(ctx, jobID, "ready", "ok", "Workspace ready — add routers when edge is online")
	s.setPercent(ctx, jobID, 100)
	_, err = s.pool.Exec(ctx, `
		UPDATE org_provision_jobs SET status = 'ready', finished_at = NOW(), error_message = NULL WHERE id = $1
	`, jobID)
	if err != nil {
		return err
	}
	slog.Info("org workspace ready", "job", jobID, "org", orgID, "edge_ready", ready)
	return nil
}

func (s *Service) failJob(ctx context.Context, jobID, orgID uuid.UUID, stepID, msg string) error {
	s.setStep(ctx, jobID, stepID, "failed", msg)
	_, _ = s.pool.Exec(ctx, `
		UPDATE org_provision_jobs SET status = 'failed', error_message = $2, finished_at = NOW() WHERE id = $1
	`, jobID, msg)
	_, _ = s.pool.Exec(ctx, `
		UPDATE org_network_profiles SET status = 'failed', last_error = $2, updated_at = NOW() WHERE org_id = $1
	`, orgID, msg)
	return errors.New(msg)
}

// GetJob loads provision job.
func (s *Service) GetJob(ctx context.Context, jobID uuid.UUID) (Job, error) {
	var j Job
	var stepsRaw []byte
	var errMsg *string
	err := s.pool.QueryRow(ctx, `
		SELECT id, org_id, owner_user_id, status, steps, percent, error_message, created_at, finished_at
		FROM org_provision_jobs WHERE id = $1
	`, jobID).Scan(&j.ID, &j.OrgID, &j.OwnerUserID, &j.Status, &stepsRaw, &j.Percent, &errMsg, &j.CreatedAt, &j.FinishedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Job{}, ErrNotFound
	}
	if err != nil {
		return Job{}, err
	}
	j.ErrorMessage = errMsg
	_ = json.Unmarshal(stepsRaw, &j.Steps)
	return j, nil
}

// VerifyJobCapability checks the provisioning capability handed back by
// CreateOrganization. A job id is an unguessable UUID, but it is still only an
// identifier: get/retry were readable by anyone who saw the URL in a browser
// history, a proxy log, or a support screenshot (signup memo §2.3 IDOR).
// A wrong or missing token reports not-found so the endpoint cannot be used to
// probe which job ids exist.
// VerifyJobCapability checks the provisioning capability handed back by
// CreateOrganization and returns the org ID associated with the job.
// A wrong or missing token reports not-found so the endpoint cannot be used to
// probe which job ids exist.
func (s *Service) VerifyJobCapability(ctx context.Context, jobID uuid.UUID, rawToken string) (uuid.UUID, error) {
	if strings.TrimSpace(rawToken) == "" {
		return uuid.Nil, ErrInvalidInput
	}
	tokHash := hashCompleteToken(rawToken)
	var orgID *uuid.UUID
	err := s.pool.QueryRow(ctx, `
		SELECT syntropy_resolve_job_org($1, $2)
	`, jobID, tokHash).Scan(&orgID)
	if err != nil {
		// Fallback for tests or direct table query
		var fallbackID uuid.UUID
		ferr := s.pool.QueryRow(ctx, `
			SELECT org_id FROM org_provision_jobs
			WHERE id = $1 AND complete_token_hash = $2
		`, jobID, tokHash).Scan(&fallbackID)
		if ferr != nil {
			if errors.Is(ferr, pgx.ErrNoRows) {
				return uuid.Nil, ErrNotFound
			}
			return uuid.Nil, ferr
		}
		return fallbackID, nil
	}
	if orgID == nil || *orgID == uuid.Nil {
		return uuid.Nil, ErrNotFound
	}
	return *orgID, nil
}

// RetryJob re-runs inventory write from platform env (still no docker).
func (s *Service) RetryJob(ctx context.Context, jobID uuid.UUID) (Job, error) {
	j, err := s.GetJob(ctx, jobID)
	if err != nil {
		return Job{}, err
	}
	if j.Status == "ready" {
		// Re-apply inventory in case ops fixed env
		_ = s.finishWorkspace(ctx, jobID, j.OrgID)
		return s.GetJob(ctx, jobID)
	}
	steps := defaultSteps()
	now := time.Now().UTC()
	steps[0].Status = "ok"
	steps[0].FinishedAt = &now
	b, _ := json.Marshal(steps)
	_, err = s.pool.Exec(ctx, `
		UPDATE org_provision_jobs SET status = 'queued', steps = $2::jsonb, percent = 25,
			error_message = NULL, finished_at = NULL
		WHERE id = $1
	`, jobID, string(b))
	if err != nil {
		return Job{}, err
	}
	if err := s.finishWorkspace(ctx, jobID, j.OrgID); err != nil {
		return s.GetJob(ctx, jobID)
	}
	return s.GetJob(ctx, jobID)
}

// CompleteTokens issues session when job is ready. Token is single-use.
func (s *Service) CompleteTokens(ctx context.Context, jobID uuid.UUID, completeToken string) (auth.TokenPair, error) {
	if strings.TrimSpace(completeToken) == "" {
		return auth.TokenPair{}, ErrInvalidInput
	}
	if _, ok := auth.ResolvedOrg(ctx); !ok {
		if orgID, err := s.VerifyJobCapability(ctx, jobID, completeToken); err == nil {
			ctx = auth.WithResolvedOrg(ctx, orgID)
		}
	}
	j, err := s.GetJob(ctx, jobID)
	if err != nil {
		return auth.TokenPair{}, err
	}
	if j.Status != "ready" {
		return auth.TokenPair{}, ErrNotReady
	}
	if j.OwnerUserID == nil {
		return auth.TokenPair{}, ErrNotFound
	}

	hash := hashCompleteToken(completeToken)
	tag, err := s.pool.Exec(ctx, `
		UPDATE org_provision_jobs
		SET completed_at = NOW()
		WHERE id = $1 AND complete_token_hash = $2 AND completed_at IS NULL
	`, jobID, hash)
	if err != nil {
		return auth.TokenPair{}, err
	}
	if tag.RowsAffected() == 0 {
		var used *time.Time
		_ = s.pool.QueryRow(ctx, `SELECT completed_at FROM org_provision_jobs WHERE id = $1`, jobID).Scan(&used)
		if used != nil {
			return auth.TokenPair{}, ErrUsed
		}
		return auth.TokenPair{}, ErrInvalidInput
	}

	var email string
	var role auth.Role
	err = s.pool.QueryRow(ctx, `
		SELECT u.email, m.role FROM users u
		JOIN org_members m ON m.user_id = u.id AND m.org_id = $2
		WHERE u.id = $1
	`, *j.OwnerUserID, j.OrgID).Scan(&email, &role)
	if err != nil {
		return auth.TokenPair{}, err
	}
	return s.auth.IssueForMember(ctx, *j.OwnerUserID, j.OrgID, role, email)
}

func newCompleteToken() (raw string, hash []byte, err error) {
	b := make([]byte, 32)
	if _, err = rand.Read(b); err != nil {
		return "", nil, err
	}
	raw = base64.RawURLEncoding.EncodeToString(b)
	sum := sha256.Sum256([]byte(raw))
	return raw, sum[:], nil
}

func hashCompleteToken(raw string) []byte {
	sum := sha256.Sum256([]byte(raw))
	return sum[:]
}

// GetNetworkProfile returns org edge inventory.
func (s *Service) GetNetworkProfile(ctx context.Context, orgID uuid.UUID) (NetworkProfile, error) {
	var p NetworkProfile
	var subnet *string
	err := s.pool.QueryRow(ctx, `
		SELECT org_id, status, wg_endpoint_host, wg_endpoint_port, wg_hub_public_key,
		       wg_subnet::text, radius_host, radius_auth_port, radius_acct_port,
		       hub_agent_base_url, provisioned_at, last_error
		FROM org_network_profiles WHERE org_id = $1
	`, orgID).Scan(
		&p.OrgID, &p.Status, &p.WGEndpointHost, &p.WGEndpointPort, &p.WGHubPublicKey,
		&subnet, &p.RadiusHost, &p.RadiusAuthPort, &p.RadiusAcctPort,
		&p.HubAgentBaseURL, &p.ProvisionedAt, &p.LastError,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return NetworkProfile{}, ErrNotFound
	}
	if err != nil {
		return NetworkProfile{}, err
	}
	p.WGSubnet = subnet
	return p, nil
}

// writeNetworkProfile copies pre-deployed platform edge config into the org inventory.
// Returns (ready, detail, err).
func (s *Service) writeNetworkProfile(ctx context.Context, orgID uuid.UUID) (bool, string, error) {
	host := strings.TrimSpace(s.edge.PublicHost)
	wgHost, wgPort := splitHostPort(s.edge.WGEndpoint, host, 51820)
	radiusHost := strings.TrimSpace(s.edge.RadiusHost)
	if radiusHost == "" || radiusHost == "radius" {
		// Inside compose, service name is "radius"; MikroTik needs public host
		radiusHost = host
	}
	pub := strings.TrimSpace(s.edge.WGHubPublicKey)
	if pub == "LAB_HUB_PUBLIC_KEY" || pub == "HUB_PUBLIC_KEY_CONFIGURE_ME" {
		pub = ""
	}
	if pub == "" {
		pub = s.liveHubPublicKey(ctx)
	}

	_, err := s.pool.Exec(ctx, `
		UPDATE org_network_profiles SET
			wg_endpoint_host = $2,
			wg_endpoint_port = $3,
			wg_hub_public_key = NULLIF($4, ''),
			wg_hub_private_key_ref = 'host:/etc/syntropy/wg/hub.key',
			wg_subnet = $5::cidr,
			radius_host = $6,
			radius_auth_port = $7,
			radius_acct_port = $8,
			hub_agent_base_url = $9,
			updated_at = NOW()
		WHERE org_id = $1
	`, orgID, wgHost, wgPort, pub, s.edge.WGSubnet, radiusHost,
		s.edge.RadiusAuthPort, s.edge.RadiusAcctPort, s.edge.HubAgentURL)
	if err != nil {
		return false, "", err
	}

	if host == "" || host == "127.0.0.1" || host == "localhost" {
		return false, "SYNTROPY_PUBLIC_HOST not set to public VPS address", nil
	}
	if pub == "" {
		return false, "hub public key is not ready yet — the WireGuard container has not published one", nil
	}
	return true, fmt.Sprintf("WG %s:%d · RADIUS %s · hub key present", wgHost, wgPort, radiusHost), nil
}

func (s *Service) liveHubPublicKey(ctx context.Context) string {
	base := strings.TrimRight(strings.TrimSpace(s.edge.HubAgentURL), "/")
	if base == "" || strings.TrimSpace(s.edge.HubAgentToken) == "" || s.httpCl == nil {
		return ""
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/internal/v1/wg/status", nil)
	if err != nil {
		return ""
	}
	req.Header.Set("X-Hub-Token", s.edge.HubAgentToken)
	res, err := s.httpCl.Do(req)
	if err != nil {
		return ""
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return ""
	}
	var st struct {
		PublicKey string `json:"public_key"`
	}
	if err := json.NewDecoder(res.Body).Decode(&st); err != nil {
		return ""
	}
	return strings.TrimSpace(st.PublicKey)
}

func (s *Service) checkHubAgent(ctx context.Context) error {
	url := strings.TrimRight(s.edge.HubAgentURL, "/") + "/healthz"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	res, err := s.httpCl.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return fmt.Errorf("status %d", res.StatusCode)
	}
	return nil
}

func (s *Service) setStep(ctx context.Context, jobID uuid.UUID, stepID, status, detail string) {
	j, err := s.GetJob(ctx, jobID)
	if err != nil {
		return
	}
	now := time.Now().UTC()
	for i := range j.Steps {
		if j.Steps[i].ID != stepID {
			continue
		}
		j.Steps[i].Status = status
		j.Steps[i].Detail = detail
		if status == "running" && j.Steps[i].StartedAt == nil {
			j.Steps[i].StartedAt = &now
		}
		if status == "ok" || status == "failed" {
			j.Steps[i].FinishedAt = &now
		}
	}
	b, _ := json.Marshal(j.Steps)
	_, _ = s.pool.Exec(ctx, `UPDATE org_provision_jobs SET steps = $2::jsonb WHERE id = $1`, jobID, string(b))
}

func (s *Service) setPercent(ctx context.Context, jobID uuid.UUID, p int) {
	_, _ = s.pool.Exec(ctx, `UPDATE org_provision_jobs SET percent = $2 WHERE id = $1`, jobID, p)
}

func splitHostPort(endpoint, fallbackHost string, fallbackPort int) (string, int) {
	endpoint = strings.TrimSpace(endpoint)
	if endpoint == "" {
		return fallbackHost, fallbackPort
	}
	if i := strings.LastIndex(endpoint, ":"); i > 0 && strings.Count(endpoint, ":") == 1 {
		host := endpoint[:i]
		var port int
		if _, err := fmt.Sscanf(endpoint[i+1:], "%d", &port); err == nil && port > 0 {
			return host, port
		}
		return host, fallbackPort
	}
	return endpoint, fallbackPort
}

// ListPlans returns active monthly plans for public onboarding catalog.
func (s *Service) ListPlans(ctx context.Context) ([]Plan, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, code, interval, amount_kobo, currency, max_sites, max_routers
		FROM platform_plans
		WHERE active AND interval = 'monthly' AND amount_kobo IS NOT NULL
		ORDER BY amount_kobo ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var plans []Plan
	for rows.Next() {
		var p Plan
		if err := rows.Scan(&p.ID, &p.Code, &p.Interval, &p.AmountKobo, &p.Currency, &p.MaxSites, &p.MaxRouters); err != nil {
			return nil, err
		}
		p.Name = formatPlanName(p.Code)
		p.TrialDays = 14
		p.Features = defaultPlanFeatures(p.MaxSites, p.MaxRouters)
		plans = append(plans, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return plans, nil
}

func formatPlanName(code string) string {
	switch code {
	case "starter-monthly":
		return "Starter"
	case "growth-monthly":
		return "Growth"
	case "scale-monthly":
		return "Scale"
	case "enterprise-monthly":
		return "Enterprise"
	default:
		name := strings.ReplaceAll(strings.TrimSuffix(code, "-monthly"), "-", " ")
		if name == "" {
			return "Plan"
		}
		return strings.ToUpper(name[:1]) + name[1:]
	}
}

func defaultPlanFeatures(maxSites, maxRouters int) []string {
	sitesLabel := fmt.Sprintf("Up to %d sites", maxSites)
	if maxSites == 1 {
		sitesLabel = "1 site included"
	}
	routersLabel := fmt.Sprintf("Up to %d routers", maxRouters)
	if maxRouters == 1 {
		routersLabel = "1 router included"
	}
	return []string{
		sitesLabel,
		routersLabel,
		"14-day full access free trial",
		"Voucher sales & captive portal",
		"Real-time accounting & analytics",
	}
}
