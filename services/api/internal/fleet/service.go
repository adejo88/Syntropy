package fleet

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/auditlog"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/kms"
	"github.com/salanium/syntropy/services/api/internal/orgs"
	"github.com/salanium/syntropy/services/api/internal/platformbilling"
	"golang.org/x/crypto/curve25519"
)

var (
	ErrNotFound     = errors.New("not found")
	ErrConflict     = errors.New("conflict")
	ErrForbidden    = errors.New("forbidden")
	ErrInvalidInput = errors.New("invalid input")
	// ErrBootstrapFrozen is the live router still on the platform secret.
	// PR 16 is the only change that removes this check.
	ErrBootstrapFrozen = errors.New("bootstrap frozen")
)

// liveBootstrapFrozenRouter is NAS syn-bbccb1b3ad5 (WireGuard 10.0.0.2).
// Bootstrap, token issue, and enroll refuse it so a re-export cannot replace
// the script that router already has.
const liveBootstrapFrozenRouter = "bbccb1b3-ad51-463b-a6bc-3fec691eb21b"

func bootstrapFrozen(routerID uuid.UUID) bool {
	return routerID.String() == liveBootstrapFrozenRouter
}

var portalSlugRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,62}[a-z0-9]$`)

func usableHubPublicKey(key string) bool {
	key = strings.TrimSpace(key)
	return key != "" && key != "LAB_HUB_PUBLIC_KEY" && key != "HUB_PUBLIC_KEY_CONFIGURE_ME"
}

// Service manages sites and routers.
type Service struct {
	pool                      *pgxpool.Pool
	kms                       kms.Provider
	hub                       *HubClient
	radiusHost                string
	radiusAuthPort            int
	radiusAcctPort            int
	wgEndpoint                string
	wgHubPublicKey            string
	portalHost                string
	apiBase                   string
	wgSubnetBase              string // e.g. 10.66.0
	bootstrapAllowEnvFallback bool
	radiusSecret              string // platform RADIUS packet secret (R1)
	fetchInsecure             bool   // HP-01 lab override: keep check-certificate=no on /tool fetch
	wgHubAddress              string // hub tunnel IP (subnet base + ".1"); empty = derive from wgSubnetBase
	syslogEnabled             bool   // RB-07: emit remote syslog when the VPS sink exists
	// edgeCACertPEM is the Syntropy root CA served at GET /pki/syntropy-root.crt
	// and referenced by bootstrap renders (EN-01): when set, rendered fetches
	// import it and run check-certificate=yes. Loaded from
	// SYNTROPY_EDGE_CA_CERT_FILE; empty keeps the legacy unvalidated fetches.
	edgeCACertPEM []byte
	// enrollTTL is the single-use enrollment-token lifetime (EN-13,
	// SYNTROPY_ENROLL_TTL; default 15m).
	enrollTTL time.Duration
	gaps      OutageGapOpener
	// coaEnsureAt / coaEnsureEvery pace the hub-address CoA registration.
	// Zero means the next handshake sync should try.
	coaEnsureAt    time.Time
	coaEnsureEvery time.Duration
	// platformBilling gates enroll and new sites/routers. Default off.
	platformBilling bool
}

// OutageGapOpener records a blackout before a fresh heartbeat overwrites the gap.
type OutageGapOpener interface {
	OpenRecoveredGap(ctx context.Context, routerID uuid.UUID, prevHeartbeat time.Time, prevUptime, newUptime *int64, observedAt time.Time) error
}

// NewService constructs fleet Service.
func NewService(pool *pgxpool.Pool, provider kms.Provider, hub *HubClient, radiusHost, wgEndpoint, wgHubPub, portalHost, apiBase string) *Service {
	s := &Service{
		pool: pool, kms: provider, hub: hub,
		radiusHost: radiusHost, radiusAuthPort: 1812, radiusAcctPort: 1813,
		wgEndpoint: wgEndpoint, wgHubPublicKey: wgHubPub,
		portalHost: portalHost, apiBase: apiBase, wgSubnetBase: "10.0.0",
		bootstrapAllowEnvFallback: true,
		fetchInsecure:             os.Getenv("SYNTROPY_FETCH_INSECURE") == "1",
		enrollTTL:                 enrollTTLFromEnv(),
	}
	// EN-01: optional trust anchor for router-side fetch validation. A missing
	// file keeps the PEM empty — renders then fall back to explicit
	// check-certificate=no with a warning, never a broken fleet.
	if p := os.Getenv("SYNTROPY_EDGE_CA_CERT_FILE"); p != "" {
		if pem, err := os.ReadFile(p); err == nil && len(pem) > 0 {
			s.edgeCACertPEM = pem
		}
	}
	return s
}

// EdgeCACertPEM exposes the configured Syntropy root CA (GET /pki/syntropy-root.crt).
func (s *Service) EdgeCACertPEM() []byte { return s.edgeCACertPEM }

// edgeCACertURL is the https URL routers fetch the CA from. Empty unless a CA
// is loaded AND the API base is a public https FQDN (a lab base has nothing to
// validate against and stays on explicit no-check).
func (s *Service) edgeCACertURL() string {
	if len(s.edgeCACertPEM) == 0 {
		return ""
	}
	u, err := url.Parse(s.apiBase)
	if err != nil || u.Scheme != "https" {
		return ""
	}
	host := hostOnlyNoPort(u.Host)
	if host == "" || host == "localhost" || net.ParseIP(host) != nil {
		return ""
	}
	return strings.TrimRight(s.apiBase, "/") + "/pki/syntropy-root.crt"
}

// WithWGSubnet sets the hub WireGuard subnet (e.g. "10.0.0.0/24") for peer IP allocation.
func (s *Service) WithWGSubnet(cidr string) *Service {
	base := subnetBase24(cidr)
	if base != "" {
		s.wgSubnetBase = base
	}
	return s
}

// WithWGHubAddress overrides the derived hub tunnel IP (SYNTROPY_WG_HUB_ADDRESS).
func (s *Service) WithWGHubAddress(addr string) *Service {
	s.wgHubAddress = strings.TrimSpace(addr)
	return s
}

// WithSyslogEnabled gates the remote-syslog emit (RB-07): routers only point
// at the hub sink once SYNTROPY_SYSLOG_ENABLE=1 says it exists.
func (s *Service) WithSyslogEnabled(enabled bool) *Service {
	s.syslogEnabled = enabled
	return s
}

// orgRADIUSSecret is the secret a new script and a tier-A nas row store.
// RouterOS caps a /radius secret at 64 characters. It is never the platform secret.
func orgRADIUSSecret(plain []byte) string {
	secret := base64.RawURLEncoding.EncodeToString(plain)
	if len(secret) > 64 {
		secret = secret[:64]
	}
	return secret
}

// coaPushSecret is the secret written onto one router's syntropy-coa-source
// row. The frozen live router stays on the platform secret. Every other
// router uses its org secret. A failed org decrypt skips that router so the
// platform secret is not written back over the script.
func coaPushSecret(routerID uuid.UUID, platformSecret, orgSecret string, orgOK bool) (string, bool) {
	if bootstrapFrozen(routerID) {
		secret := strings.TrimSpace(platformSecret)
		if secret == "" {
			return "", false
		}
		return secret, true
	}
	if !orgOK {
		return "", false
	}
	secret := strings.TrimSpace(orgSecret)
	if secret == "" {
		return "", false
	}
	return secret, true
}

func (s *Service) loadOrgRADIUSSecret(ctx context.Context, orgID uuid.UUID) (string, error) {
	if s.kms == nil || s.pool == nil {
		return "", fmt.Errorf("%w: org radius secret missing", ErrInvalidInput)
	}
	var ct, dek []byte
	var keyID string
	var keyVer int
	err := s.pool.QueryRow(ctx, `
		SELECT radius_secret_ciphertext, radius_secret_dek_wrapped, radius_secret_kms_key_id, radius_secret_key_version
		FROM organizations WHERE id = $1
	`, orgID).Scan(&ct, &dek, &keyID, &keyVer)
	if err != nil {
		return "", err
	}
	if len(ct) == 0 {
		return "", fmt.Errorf("%w: org radius secret missing", ErrInvalidInput)
	}
	plain, err := s.kms.Decrypt(kms.Envelope{Ciphertext: ct, DEKWrapped: dek, KeyID: keyID, KeyVersion: keyVer}, kms.AAD(orgID, kms.PurposeRadiusSecret))
	if err != nil {
		return "", err
	}
	secret := orgRADIUSSecret(plain)
	if secret == "" {
		return "", fmt.Errorf("%w: org radius secret missing", ErrInvalidInput)
	}
	return secret, nil
}

// coaSecretForRouter picks the CoA-row secret without contacting the router.
// The frozen id never loads the org secret.
func (s *Service) coaSecretForRouter(ctx context.Context, routerID, orgID uuid.UUID) (string, bool) {
	if bootstrapFrozen(routerID) {
		return coaPushSecret(routerID, s.radiusSecret, "", false)
	}
	orgSecret, err := s.loadOrgRADIUSSecret(ctx, orgID)
	if err != nil {
		return "", false
	}
	return coaPushSecret(routerID, s.radiusSecret, orgSecret, true)
}

// hubWGAddress is the hub's tunnel IP — the subnet base plus ".1", the host
// octet peerip.go reserves for the hub. RB-03 (CoA pin) and RB-07 (syslog
// target) both key off it; empty means the subnet was never configured.
func (s *Service) hubWGAddress() string {
	if s.wgHubAddress != "" {
		return s.wgHubAddress
	}
	if s.wgSubnetBase == "" {
		return ""
	}
	return s.wgSubnetBase + ".1"
}

// WithOutageGaps records power-cut gaps before handshake and telemetry overwrite them.
func (s *Service) WithOutageGaps(g OutageGapOpener) *Service {
	s.gaps = g
	return s
}

// WithRadiusSecret sets the platform-wide RADIUS shared secret (CGNAT catch-all).
func (s *Service) WithRadiusSecret(secret string) *Service {
	s.radiusSecret = strings.TrimSpace(secret)
	return s
}

// WithRadiusPorts sets MikroTik RADIUS auth/acct UDP ports (default 1812/1813).
func (s *Service) WithRadiusPorts(auth, acct int) *Service {
	if auth > 0 {
		s.radiusAuthPort = auth
	}
	if acct > 0 {
		s.radiusAcctPort = acct
	}
	return s
}

// WithBootstrapEnvFallback allows .rsc generation without ready org_network_profiles (lab only).
func (s *Service) WithBootstrapEnvFallback(allow bool) *Service {
	s.bootstrapAllowEnvFallback = allow
	return s
}

// WithPlatformBilling turns on the Syntropy subscription gate. Off by default
// so a company keeps enrolling when the flag is unset.
func (s *Service) WithPlatformBilling(on bool) *Service {
	s.platformBilling = on
	return s
}

func (s *Service) gate(ctx context.Context, orgID uuid.UUID, action platformbilling.Action) error {
	if !s.platformBilling {
		return nil
	}
	return platformbilling.Allow(ctx, s.pool, orgID, action)
}

// ErrEdgeNotReady is returned when org Stage-2 inventory is not ready.
var ErrEdgeNotReady = errors.New("edge not ready")

// Site is a physical location.
type Site struct {
	ID        uuid.UUID       `json:"id"`
	OrgID     uuid.UUID       `json:"org_id"`
	Name      string          `json:"name"`
	Timezone  string          `json:"timezone"`
	Branding  json.RawMessage `json:"branding,omitempty"`
	CreatedAt time.Time       `json:"created_at"`
	UpdatedAt time.Time       `json:"updated_at"`
}

// Router is a NAS.
type Router struct {
	ID                  uuid.UUID  `json:"id"`
	OrgID               uuid.UUID  `json:"org_id"`
	SiteID              uuid.UUID  `json:"site_id"`
	Name                string     `json:"name"`
	PortalSlug          string     `json:"portal_slug"`
	NasIdentifier       string     `json:"nas_identifier"`
	EnforcementMode     string     `json:"enforcement_mode"`
	HotspotLoginBaseURL *string    `json:"hotspot_login_base_url,omitempty"`
	WGPublicKey         *string    `json:"wg_public_key,omitempty"`
	WGAllowedIP         *string    `json:"wg_allowed_ip,omitempty"`
	Status              string     `json:"status"`
	LastHandshakeAt     *time.Time `json:"last_handshake_at,omitempty"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
	// Setup wizard fields (migration 000011)
	Location             *string           `json:"location,omitempty"`
	Description          *string           `json:"description,omitempty"`
	HotspotDNSName       *string           `json:"hotspot_dns_name,omitempty"`
	WANInterface         string            `json:"wan_interface,omitempty"`
	SetupState           string            `json:"setup_state,omitempty"`
	AllowOfflineConfig   bool              `json:"allow_offline_config,omitempty"`
	DesiredNetworkConfig json.RawMessage   `json:"desired_network_config,omitempty"`
	LastApplyReportRaw   []byte            `json:"-"`
	LastApplyReport      []ApplyReportItem `json:"last_apply_report,omitempty"`
	BootstrapMode        *string           `json:"bootstrap_mode,omitempty"`
	SetupCompletedAt     *time.Time        `json:"setup_completed_at,omitempty"`
	LastInterfaces       json.RawMessage   `json:"-"`
	LastInterfacesAt     *time.Time        `json:"-"`
	AntiSharing          bool              `json:"anti_sharing"`
}

// CreateSite inserts a site.
func (s *Service) CreateSite(ctx context.Context, orgID uuid.UUID, role auth.Role, name, tz string) (Site, error) {
	if !auth.CanWriteOrg(role) {
		return Site{}, ErrForbidden
	}
	if name == "" {
		return Site{}, ErrInvalidInput
	}
	if tz == "" {
		tz = "Africa/Lagos"
	}
	if err := s.gate(ctx, orgID, platformbilling.ActNewSite); err != nil {
		return Site{}, err
	}
	var site Site
	err := s.pool.QueryRow(ctx, `
		INSERT INTO sites (org_id, name, timezone) VALUES ($1,$2,$3)
		RETURNING id, org_id, name, timezone, branding, created_at, updated_at
	`, orgID, name, tz).Scan(&site.ID, &site.OrgID, &site.Name, &site.Timezone, &site.Branding, &site.CreatedAt, &site.UpdatedAt)
	if err != nil {
		if strings.Contains(err.Error(), "unique") {
			return Site{}, ErrConflict
		}
		return Site{}, err
	}
	return site, nil
}

// ListSites lists org sites.
func (s *Service) ListSites(ctx context.Context, orgID uuid.UUID) ([]Site, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, org_id, name, timezone, branding, created_at, updated_at FROM sites
		WHERE org_id = $1 ORDER BY name
	`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Site
	for rows.Next() {
		var site Site
		if err := rows.Scan(&site.ID, &site.OrgID, &site.Name, &site.Timezone, &site.Branding, &site.CreatedAt, &site.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, site)
	}
	return out, rows.Err()
}

// GetSite loads one site.
func (s *Service) GetSite(ctx context.Context, orgID, siteID uuid.UUID) (Site, error) {
	var site Site
	err := s.pool.QueryRow(ctx, `
		SELECT id, org_id, name, timezone, branding, created_at, updated_at
		FROM sites WHERE id = $1 AND org_id = $2
	`, siteID, orgID).Scan(&site.ID, &site.OrgID, &site.Name, &site.Timezone, &site.Branding, &site.CreatedAt, &site.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Site{}, ErrNotFound
	}
	return site, err
}

// PutSiteBranding replaces site captive-portal branding JSON.
func (s *Service) PutSiteBranding(ctx context.Context, orgID, siteID uuid.UUID, role auth.Role, branding json.RawMessage) (Site, error) {
	if !auth.CanWriteOrg(role) {
		return Site{}, ErrForbidden
	}
	if len(branding) == 0 || !json.Valid(branding) {
		return Site{}, ErrInvalidInput
	}
	clean, err := sanitizeBrandingJSON(branding)
	if err != nil {
		return Site{}, fmt.Errorf("%w: %s", ErrInvalidInput, err.Error())
	}
	branding = clean
	var site Site
	err = s.pool.QueryRow(ctx, `
		UPDATE sites SET branding = $3::jsonb, updated_at = NOW()
		WHERE id = $1 AND org_id = $2
		RETURNING id, org_id, name, timezone, branding, created_at, updated_at
	`, siteID, orgID, string(branding)).Scan(
		&site.ID, &site.OrgID, &site.Name, &site.Timezone, &site.Branding, &site.CreatedAt, &site.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Site{}, ErrNotFound
	}
	return site, err
}

// PutSiteMedia stores an image and points branding.{kind}_url at the public path.
func (s *Service) PutSiteMedia(ctx context.Context, orgID, siteID uuid.UUID, role auth.Role, kind, contentType string, data []byte) (string, error) {
	if !auth.CanWriteOrg(role) {
		return "", ErrForbidden
	}
	if err := ValidateMedia(kind, contentType, len(data)); err != nil {
		return "", err
	}
	if _, err := s.GetSite(ctx, orgID, siteID); err != nil {
		return "", err
	}
	ct := strings.ToLower(strings.TrimSpace(contentType))
	if i := strings.Index(ct, ";"); i >= 0 {
		ct = strings.TrimSpace(ct[:i])
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO site_media (org_id, site_id, kind, content_type, bytes, byte_size)
		VALUES ($1,$2,$3,$4,$5,$6)
		ON CONFLICT (site_id, kind) DO UPDATE SET
			content_type = EXCLUDED.content_type,
			bytes = EXCLUDED.bytes,
			byte_size = EXCLUDED.byte_size,
			created_at = NOW()
	`, orgID, siteID, kind, ct, data, len(data))
	if err != nil {
		return "", err
	}
	url := PublicMediaPath(siteID, kind)
	key := brandingURLKeyForKind(kind)
	if key != "" {
		_, _ = s.pool.Exec(ctx, `
			UPDATE sites SET
				branding = COALESCE(branding, '{}'::jsonb) || jsonb_build_object($3::text, $4::text),
				updated_at = NOW()
			WHERE id = $1 AND org_id = $2
		`, siteID, orgID, key, url)
	}
	return url, nil
}

// GetPublicSiteMedia returns bytes for the unauthenticated portal <img>.
func (s *Service) GetPublicSiteMedia(ctx context.Context, siteID uuid.UUID, kind string) (contentType string, data []byte, err error) {
	switch kind {
	case "logo", "banner", "background":
	default:
		return "", nil, ErrInvalidInput
	}
	err = s.pool.QueryRow(ctx, `
		SELECT content_type, bytes FROM site_media WHERE site_id = $1 AND kind = $2
	`, siteID, kind).Scan(&contentType, &data)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil, ErrNotFound
	}
	return contentType, data, err
}

// RouterStatus is WireGuard + hardware telemetry for a NAS.
type RouterStatus struct {
	RouterID        uuid.UUID  `json:"router_id"`
	Status          string     `json:"status"`
	Online          bool       `json:"online"`
	LastHandshakeAt *time.Time `json:"last_handshake_at,omitempty"`
	WGAllowedIP     *string    `json:"wg_allowed_ip,omitempty"`
	CPULoadPct      *float64   `json:"cpu_load_pct,omitempty"`
	MemoryUsedPct   *float64   `json:"memory_used_pct,omitempty"`
	UptimeSec       *int64     `json:"uptime_sec,omitempty"`
	TemperatureC    *float64   `json:"temperature_c,omitempty"`
	TxBps           *int64     `json:"tx_bps,omitempty"`
	RxBps           *int64     `json:"rx_bps,omitempty"`
	DiskUsedPct     *float64   `json:"disk_used_pct,omitempty"`
	OSVersion       *string    `json:"os_version,omitempty"` // RB-13
	BoardName       *string    `json:"board_name,omitempty"` // RB-13
	Firmware        *string    `json:"firmware,omitempty"`   // RB-13
	TelemetryAt     *time.Time `json:"telemetry_at,omitempty"`
	Live            bool       `json:"live"`
	Stale           bool       `json:"stale"`
	// EN-17: onboarding progress (separate from liveness `status`).
	ProvisionStage string     `json:"provision_stage,omitempty"`
	StageDetail    string     `json:"stage_detail,omitempty"`
	StageUpdatedAt *time.Time `json:"stage_updated_at,omitempty"`
	// ProvisionStatus is the staged-bootstrap rail (pending_paste/connected/configuring/ready/failed).
	ProvisionStatus string `json:"provision_status,omitempty"`
	Stage2Cursor    int    `json:"stage2_cursor,omitempty"`
}

// ReconcileHubPeers ensures every router with a WG public key is registered on the hub.
// Safe to call repeatedly (idempotent upsert). Fixes silent peer-registration failures.
func (s *Service) ReconcileHubPeers(ctx context.Context) (n int, err error) {
	if s.hub == nil || !s.hub.Enabled() {
		return 0, nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, org_id, wg_public_key, host(wg_allowed_ip)::text
		FROM routers
		WHERE wg_public_key IS NOT NULL AND wg_public_key <> ''
		  AND wg_allowed_ip IS NOT NULL
	`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, orgID uuid.UUID
		var pub, ip string
		if err := rows.Scan(&id, &orgID, &pub, &ip); err != nil {
			return n, err
		}
		if ip == "" {
			continue
		}
		if !strings.Contains(ip, "/") {
			ip += "/32"
		}
		if err := s.hub.UpsertPeer(ctx, pub, ip, id.String(), orgID.String()); err != nil {
			return n, fmt.Errorf("reconcile peer %s: %w", pub, err)
		}
		n++
	}
	return n, rows.Err()
}

// SyncHandshakes pulls live WireGuard peer handshakes from hub-agent and updates routers.
// Called periodically by the worker so Admin "Online" reflects real tunnel state.
func (s *Service) SyncHandshakes(ctx context.Context) (updated int, err error) {
	if s.hub == nil || !s.hub.Enabled() {
		return 0, nil
	}
	peers, err := s.hub.ListLivePeers(ctx)
	if err != nil {
		return 0, err
	}
	for _, p := range peers {
		if p.PublicKey == "" {
			continue
		}
		var hs *time.Time
		status := "offline"
		if p.LastHandshakeAt != nil {
			hs = p.LastHandshakeAt
			if time.Since(*p.LastHandshakeAt) < 3*time.Minute {
				status = "online"
			}
		}
		if s.gaps != nil && hs != nil {
			var routerID uuid.UUID
			var prev *time.Time
			var uptime *int64
			qerr := s.pool.QueryRow(ctx, `
				SELECT id, GREATEST(last_handshake_at, telemetry_at), uptime_sec
				FROM routers WHERE wg_public_key = $1
			`, p.PublicKey).Scan(&routerID, &prev, &uptime)
			if qerr == nil && prev != nil {
				if err := s.gaps.OpenRecoveredGap(ctx, routerID, *prev, uptime, nil, hs.UTC()); err != nil {
					slog.Error("outage gap", "error", err, "router", routerID, "component", "fleet")
				}
			}
		}
		tag, e := s.pool.Exec(ctx, `
			UPDATE routers SET
				status = $2,
				last_handshake_at = COALESCE($3::timestamptz, last_handshake_at),
				updated_at = NOW()
			WHERE wg_public_key = $1
		`, p.PublicKey, status, hs)
		if e != nil {
			return updated, e
		}
		updated += int(tag.RowsAffected())
		var orgID, routerID uuid.UUID
		if err := s.pool.QueryRow(ctx, `SELECT id, org_id FROM routers WHERE wg_public_key = $1`, p.PublicKey).Scan(&routerID, &orgID); err == nil {
			online := status == "online"
			_ = s.patchRouterHealth(ctx, orgID, routerID, routerHealthPatch{tunnel: boolPtr(online), degraded: !online})
		}
	}
	// Online with no handshake for 3+ minutes → offline (keeps UI honest).
	_, _ = s.pool.Exec(ctx, `
		UPDATE routers SET status = 'offline', updated_at = NOW()
		WHERE status = 'online'
		  AND (last_handshake_at IS NULL OR last_handshake_at < NOW() - INTERVAL '3 minutes')
	`)
	s.degradeOfflineRouterHealth(ctx)
	s.retainStage2Journal(ctx)
	s.ensureCoASource(ctx)
	s.queueStagedConnected(ctx)
	s.reconcileEdgePolicies(ctx)
	// RB-06 (HP-05 automatic): a bootstrapped router that is Online gets the
	// hardening pack pushed over the tunnel. The tunnel being up is the
	// lockout-safe precondition; the marker + pending-event guard keep this
	// idempotent across sync runs. Best-effort — a failed insert retries next sync.
	_, _ = s.pool.Exec(ctx, `
		INSERT INTO outbox (org_id, aggregate_type, aggregate_id, event_type, payload)
		SELECT r.org_id, 'router', r.id, 'router_hardening', jsonb_build_object('router_id', r.id::text)
		FROM routers r
		WHERE r.status = 'online'
		  AND r.hardening_pushed_at IS NULL
		  AND r.bootstrap_secrets_delivered_at IS NOT NULL
		  AND r.provision_status IS NULL
		  AND NOT EXISTS (
			SELECT 1 FROM outbox o
			WHERE o.event_type = 'router_hardening' AND o.aggregate_id = r.id
			  AND o.status IN ('pending', 'processing')
		  )
	`)
	if err := s.recordPresence(ctx); err != nil {
		return updated, err
	}
	return updated, nil
}

// ensureCoASource registers the hub tunnel IP on each online router so CoA
// from 10.0.0.1 (the hub) is answered. RouterOS ignores CoA whose source is
// not listed in /radius. The edge API user cannot set a RADIUS secret (it
// lacks the sensitive policy), so this logs in as the bootstrap management
// user in group full. The secret is chosen per router: a shared platform
// secret would replace the org secret the script wrote on syntropy-coa-source.
// The frozen live router stays on the platform secret. A failed push retries
// in 5 minutes; a success is re-checked daily in case the router was reset.
func (s *Service) ensureCoASource(ctx context.Context) {
	if s.pool == nil || s.hub == nil || !s.hub.Enabled() {
		return
	}
	if s.coaEnsureEvery > 0 && time.Since(s.coaEnsureAt) < s.coaEnsureEvery {
		return
	}
	s.coaEnsureAt = time.Now()
	s.coaEnsureEvery = 5 * time.Minute
	hub := strings.TrimSpace(s.hubWGAddress())
	if hub == "" {
		return
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, org_id, host(wg_allowed_ip)
		FROM routers
		WHERE status = 'online' AND bootstrap_secrets_delivered_at IS NOT NULL
		  AND wg_allowed_ip IS NOT NULL
	`)
	if err != nil {
		slog.Warn("coa source lookup", "error", err, "component", "fleet")
		return
	}
	defer rows.Close()
	n, failed := 0, 0
	for rows.Next() {
		var id, org uuid.UUID
		var ip string
		if err := rows.Scan(&id, &org, &ip); err != nil {
			failed++
			continue
		}
		n++
		user, pass, credErr := s.existingRouterAdmin(ctx, org, id)
		if credErr != nil || pass == "" {
			failed++
			slog.Warn("coa source push", "router", id, "reason", "router admin credentials unavailable", "component", "fleet")
			continue
		}
		if inst, ierr := s.installNamedAdmin(ctx, org, id, user, pass); ierr != nil || !inst.Applied {
			reason := inst.Reason
			if ierr != nil {
				reason = ierr.Error()
			}
			slog.Warn("named admin install", "router", id, "reason", reason, "component", "fleet")
		} else if disable, derr := s.PushGuardedAdminDisable(ctx, org, id); derr != nil || !disable.Applied {
			reason := disable.Reason
			if derr != nil {
				reason = derr.Error()
			}
			slog.Warn("factory admin disable deferred", "router", id, "reason", redactCoAReason(reason, pass, ""), "component", "fleet")
		}
		// A router that is already Ready does not replay Stage 2, so the
		// payment allowlist from the Connect script has to be pushed here.
		if gerr := s.syncCanonicalWalledGarden(ctx, org, id); gerr != nil {
			slog.Warn("walled garden sync", "router", id, "reason", gerr.Error(), "component", "fleet")
		}
		secret, ok := s.coaSecretForRouter(ctx, id, org)
		if !ok {
			failed++
			slog.Warn("coa source push", "router", id, "reason", "radius secret unavailable", "component", "fleet")
			continue
		}
		ops := CoASourceOps(hub, secret)
		if len(ops) == 0 {
			failed++
			continue
		}
		res, err := s.hub.ApplyOps(ctx, ip, user, pass, ops)
		if adminLoginRejected(err) {
			// The named admin account on this router rejected the stored
			// password. The edge API user can log in; it can add the RADIUS
			// client only after its group has the password and sensitive policies.
			edge, edgeErr := s.PushRouterOps(ctx, org, id, auth.RoleOwner, ops)
			if edgeErr != nil || !edge.Applied {
				failed++
				reason := edge.Reason
				if edgeErr != nil {
					reason = edgeErr.Error()
				}
				slog.Warn("coa source push", "router", id, "reason", redactCoAReason(reason, pass, secret), "component", "fleet")
				continue
			}
			slog.Info("coa source applied", "router", id, "hub", s.hubWGAddress(), "note", coaOpsNote(edge.Results), "component", "fleet")
			continue
		}
		if err != nil || !coaOpsApplied(res) {
			failed++
			reason := coaOpsReason(res)
			if err != nil {
				reason = err.Error()
			}
			slog.Warn("coa source push", "router", id, "reason", redactCoAReason(reason, pass, secret), "component", "fleet")
			continue
		}
		slog.Info("coa source applied", "router", id, "hub", s.hubWGAddress(), "note", coaOpsNote(res), "component", "fleet")
	}
	if err := rows.Err(); err != nil {
		slog.Warn("coa source lookup", "error", err, "component", "fleet")
		return
	}
	if n > 0 && failed == 0 {
		s.coaEnsureEvery = 24 * time.Hour
	}
}

func coaOpsApplied(res []HubOpResult) bool {
	if len(res) == 0 {
		return false
	}
	for _, pr := range res {
		if !pr.OK {
			return false
		}
	}
	return true
}

func coaOpsNote(res []HubOpResult) string {
	var parts []string
	for _, pr := range res {
		if pr.Note == "" || pr.Note == "no matching entries; skipped" {
			continue
		}
		parts = append(parts, pr.Note)
	}
	return strings.Join(parts, "; ")
}

func coaOpsReason(res []HubOpResult) string {
	for _, pr := range res {
		if !pr.OK {
			return fmt.Sprintf("op %d (%s %s) failed: %s", pr.Index, pr.Menu, pr.Action, pr.Error)
		}
	}
	return "router did not apply the coa source"
}

func adminLoginRejected(err error) bool {
	return err != nil && strings.Contains(err.Error(), "invalid user name or password")
}

func redactCoAReason(reason, pass, secret string) string {
	if pass != "" {
		reason = strings.ReplaceAll(reason, pass, "[redacted]")
	}
	if secret != "" {
		reason = strings.ReplaceAll(reason, secret, "[redacted]")
	}
	return reason
}

// HardeningPackOpsFor derives HardeningPackFull for one router from its own
// tunnel assignment (never operator free-text). Used by the auto-push (RB-06)
// and the manual push endpoint so both carry the identical batch.
func (s *Service) HardeningPackOpsFor(ctx context.Context, orgID, routerID uuid.UUID) ([]ConfigOp, error) {
	var (
		wgIP      *string
		adminUser *string
	)
	err := s.pool.QueryRow(ctx, `
		SELECT wg_allowed_ip::text, router_admin_user
		FROM routers WHERE id = $1 AND org_id = $2
	`, routerID, orgID).Scan(&wgIP, &adminUser)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	mgmtSubnet := ""
	if wgIP != nil && strings.TrimSpace(*wgIP) != "" {
		mgmtSubnet = deriveMgmtSubnet(*wgIP)
	}
	return HardeningPackFull(HardeningPackParams{
		MgmtSubnet:  mgmtSubnet,
		OOBMgmtCIDR: "192.168.88.0/24",
		HubAddress:  s.hubWGAddress(),
	}), nil
}

// AutoHardeningPush pushes HardeningPackFull to an online router and stamps it
// done (RB-06). Called from the outbox worker on router_hardening events.
func (s *Service) AutoHardeningPush(ctx context.Context, orgID, routerID uuid.UUID) error {
	if _, err := s.GetRouter(ctx, orgID, routerID); err != nil {
		return err
	}
	var pushed *time.Time
	if err := s.pool.QueryRow(ctx, `SELECT hardening_pushed_at FROM routers WHERE id = $1`, routerID).Scan(&pushed); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if pushed != nil {
		return nil // already converged
	}
	ops, err := s.HardeningPackOpsFor(ctx, orgID, routerID)
	if err != nil {
		return err
	}
	out, err := s.PushRouterOps(ctx, orgID, routerID, auth.RoleOwner, ops)
	if err != nil {
		return err
	}
	if !out.Applied {
		return errors.New("hardening push not applied: " + out.Reason)
	}
	// The guarded admin disable needs the named-admin credential (edge push
	// user lacks the password policy) — best-effort; retried next sync while
	// hardening_pushed_at stays unset… it is set here, so a failure is logged
	// and surfaces via the manual push.
	if disable, derr := s.PushGuardedAdminDisable(ctx, orgID, routerID); derr == nil && !disable.Applied {
		slog.Warn("guarded admin disable deferred", "reason", disable.Reason, "component", "fleet")
	}
	// EN-15/17: seeded routers never carried a telemetry scheduler (the
	// token-bearing URL must not ride the seed artifact) — the beacon arrives
	// over the tunnel as part of this same convergence. Keyed-bootstrap
	// routers already have it; the push is idempotent.
	if telOps, terr := s.MetricsEnableOps(ctx, routerID); terr != nil {
		slog.Warn("telemetry ops unavailable", "error", terr, "component", "fleet")
	} else if tout, terr := s.PushRouterOps(ctx, orgID, routerID, auth.RoleOwner, telOps); terr != nil {
		slog.Warn("telemetry push failed", "error", terr, "component", "fleet")
	} else if !tout.Applied {
		slog.Warn("telemetry push deferred", "reason", tout.Reason, "component", "fleet")
	}
	// EN-17: hardening converged → provisioning stage 'hardened'.
	_, err = s.pool.Exec(ctx, `
		UPDATE routers SET hardening_pushed_at = NOW(),
			provision_stage = CASE
				WHEN stage_rank(provision_stage) < stage_rank('hardened') THEN 'hardened'
				ELSE provision_stage END,
			stage_detail = CASE
				WHEN stage_rank(provision_stage) < stage_rank('hardened') THEN ''
				ELSE stage_detail END,
			stage_updated_at = CASE
				WHEN stage_rank(provision_stage) < stage_rank('hardened') THEN NOW()
				ELSE stage_updated_at END,
			updated_at = NOW() WHERE id = $1
	`, routerID)
	return err
}

// PushGuardedAdminDisable runs the single guarded factory-admin disable
// (RB-08) authenticated as the NAMED router admin. /user set disabled
// requires the `password` policy, which the least-privilege syntropy-edge
// push user deliberately lacks — device-verified 2026-10-04 ("not enough
// permissions (9)").
func (s *Service) PushGuardedAdminDisable(ctx context.Context, orgID, routerID uuid.UUID) (PushOutcome, error) {
	// The live router is frozen: no delete or config push from the API.
	if bootstrapFrozen(routerID) {
		return PushOutcome{}, ErrBootstrapFrozen
	}
	r, err := s.GetRouter(ctx, orgID, routerID)
	if err != nil {
		return PushOutcome{}, err
	}
	st, err := s.GetRouterStatus(ctx, orgID, routerID)
	if err != nil {
		return PushOutcome{}, err
	}
	out := PushOutcome{}
	if !st.Online || r.WGAllowedIP == nil || !s.hub.Enabled() {
		out.Reason = "router offline or management tunnel unavailable"
		return out, nil
	}
	adminUser, adminPass, err := s.EnsureRouterAdminCredential(ctx, orgID, routerID)
	if err != nil || adminPass == "" || adminUser == "" {
		out.Reason = "named admin credential unavailable"
		return out, nil
	}
	out.Attempted = true
	res, err := s.hub.ApplyOps(ctx, strings.Split(*r.WGAllowedIP, "/")[0], adminUser, adminPass,
		[]ConfigOp{{Menu: "/user", Action: OpActionDisableFactoryAdmin}})
	if err != nil {
		out.Reason = "push failed: " + err.Error()
		return out, nil
	}
	out.Results = res
	for _, pr := range res {
		if !pr.OK {
			out.Reason = fmt.Sprintf("op %d (%s %s) failed: %s", pr.Index, pr.Menu, pr.Action, pr.Error)
			return out, nil
		}
	}
	out.Applied = true
	return out, nil
}

// HotspotDisconnectByBinding resolves org/router/username from an
// entitlement's binding and runs HotspotDisconnectFallback.
func (s *Service) HotspotDisconnectByBinding(ctx context.Context, entID uuid.UUID) (PushOutcome, *uuid.UUID) {
	var orgID, routerID uuid.UUID
	var username string
	err := s.pool.QueryRow(ctx, `
		SELECT e.org_id, COALESCE(sb.nas_id, e.router_id), COALESCE(sb.radius_username,'')
		FROM entitlements e
		LEFT JOIN session_bindings sb ON sb.entitlement_id = e.id
		WHERE e.id = $1
	`, entID).Scan(&orgID, &routerID, &username)
	if err != nil || username == "" || routerID == uuid.Nil {
		return PushOutcome{Reason: "binding not resolvable"}, nil
	}
	out, err := s.HotspotDisconnectFallback(ctx, orgID, routerID, username)
	if err != nil {
		return PushOutcome{Reason: err.Error()}, &routerID
	}
	return out, &routerID
}

// HotspotDisconnectSessionByBinding resolves an exact open accounting session
// and its current NAS before removing it through the router API.
func (s *Service) HotspotDisconnectSessionByBinding(ctx context.Context, entID uuid.UUID, acctUniqueID string) (PushOutcome, *uuid.UUID) {
	if acctUniqueID == "" {
		return PushOutcome{Reason: "accounting session required"}, nil
	}
	var orgID, routerID uuid.UUID
	var username, sessionID string
	err := s.pool.QueryRow(ctx, `
		SELECT e.org_id, r.id, ra.username, ra.acctsessionid
		FROM entitlements e
		LEFT JOIN session_bindings sb ON sb.entitlement_id=e.id
		JOIN radacct ra ON ra.username=COALESCE(sb.radius_username,e.radius_username)
			AND ra.acctuniqueid=$2 AND ra.acctstoptime IS NULL
		JOIN routers r ON r.org_id=e.org_id AND host(r.wg_allowed_ip)=host(ra.nasipaddress)
		WHERE e.id=$1
	`, entID, acctUniqueID).Scan(&orgID, &routerID, &username, &sessionID)
	if err != nil || username == "" || sessionID == "" || routerID == uuid.Nil {
		return PushOutcome{Reason: "exact session binding not resolvable"}, nil
	}
	out, err := s.HotspotDisconnectSessionFallback(ctx, orgID, routerID, username, sessionID)
	if err != nil {
		return PushOutcome{Reason: err.Error()}, &routerID
	}
	return out, &routerID
}

// HotspotDisconnectFallback removes hotspot active sessions via the typed op
// push (RB bench fallback): used when RADIUS CoA Disconnect gets no ACK —
// RouterOS 7.24 silently drops CoA for sessions whose acct-session-id it does
// not recognize (device-verified 2026-10-05).
func (s *Service) HotspotDisconnectFallback(ctx context.Context, orgID, routerID uuid.UUID, username string) (PushOutcome, error) {
	return s.HotspotDisconnectSessionFallback(ctx, orgID, routerID, username, "")
}

// HotspotDisconnectSessionFallback restricts the fallback to one RouterOS
// session-id when supplied. The legacy username-only form remains for revoke
// and expiry operations whose scope is the entire entitlement.
func (s *Service) HotspotDisconnectSessionFallback(ctx context.Context, orgID, routerID uuid.UUID, username, sessionID string) (PushOutcome, error) {
	out := PushOutcome{}
	if username == "" {
		out.Reason = "no username"
		return out, nil
	}
	params := map[string]string{"user": username}
	if sessionID != "" {
		params["session_id"] = sessionID
	}
	ops := []ConfigOp{{
		Menu:   "/ip/hotspot/active",
		Action: OpActionDisconnectSession,
		Params: params,
	}}
	return s.PushRouterOps(ctx, orgID, routerID, auth.RoleOwner, ops)
}

// GetRouterStatus returns tunnel + last reported hardware telemetry.
func (s *Service) GetRouterStatus(ctx context.Context, orgID, routerID uuid.UUID) (RouterStatus, error) {
	return s.getRouterStatus(ctx, orgID, routerID, true)
}

func (s *Service) getRouterStatus(ctx context.Context, orgID, routerID uuid.UUID, live bool) (RouterStatus, error) {
	if live {
		s.pullLiveMetrics(ctx, orgID, routerID)
	}
	var st RouterStatus
	var status string
	err := s.pool.QueryRow(ctx, `
		SELECT id, status, last_handshake_at, wg_allowed_ip::text,
		       cpu_load_pct, memory_used_pct, uptime_sec, temperature_c,
		       tx_bps, rx_bps, disk_used_pct, os_version, board_name, firmware, telemetry_at,
		       provision_stage, stage_detail, stage_updated_at,
		       COALESCE(provision_status, ''), stage2_cursor
		FROM routers WHERE id = $1 AND org_id = $2
	`, routerID, orgID).Scan(
		&st.RouterID, &status, &st.LastHandshakeAt, &st.WGAllowedIP,
		&st.CPULoadPct, &st.MemoryUsedPct, &st.UptimeSec, &st.TemperatureC,
		&st.TxBps, &st.RxBps, &st.DiskUsedPct, &st.OSVersion, &st.BoardName, &st.Firmware, &st.TelemetryAt,
		&st.ProvisionStage, &st.StageDetail, &st.StageUpdatedAt,
		&st.ProvisionStatus, &st.Stage2Cursor,
	)
	if err != nil {
		err = s.pool.QueryRow(ctx, `
			SELECT id, status, last_handshake_at, wg_allowed_ip::text,
			       cpu_load_pct, memory_used_pct, uptime_sec, temperature_c,
			       tx_bps, rx_bps, telemetry_at
			FROM routers WHERE id = $1 AND org_id = $2
		`, routerID, orgID).Scan(
			&st.RouterID, &status, &st.LastHandshakeAt, &st.WGAllowedIP,
			&st.CPULoadPct, &st.MemoryUsedPct, &st.UptimeSec, &st.TemperatureC,
			&st.TxBps, &st.RxBps, &st.TelemetryAt,
		)
	}
	if err != nil {
		err = s.pool.QueryRow(ctx, `
			SELECT id, status, last_handshake_at, wg_allowed_ip::text,
			       cpu_load_pct, memory_used_pct, uptime_sec, temperature_c,
			       tx_bps, rx_bps, telemetry_at
			FROM routers WHERE id = $1 AND org_id = $2
		`, routerID, orgID).Scan(
			&st.RouterID, &status, &st.LastHandshakeAt, &st.WGAllowedIP,
			&st.CPULoadPct, &st.MemoryUsedPct, &st.UptimeSec, &st.TemperatureC,
			&st.TxBps, &st.RxBps, &st.TelemetryAt,
		)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return RouterStatus{}, ErrNotFound
	}
	if err != nil {
		return RouterStatus{}, err
	}
	st.Status = status
	st.Online = status == "online"
	if st.LastHandshakeAt != nil && time.Since(*st.LastHandshakeAt) < 3*time.Minute {
		st.Online = true
		if st.Status == "pending" || st.Status == "offline" {
			st.Status = "online"
		}
	}
	if st.TelemetryAt != nil && time.Since(*st.TelemetryAt) < 90*time.Second {
		st.Live = true
	}
	if st.TelemetryAt == nil || time.Since(*st.TelemetryAt) > 2*time.Minute {
		st.Stale = true
	}
	return st, nil
}

// pullLiveMetrics asks hub-agent to read RouterOS /system/resource over WireGuard.
func (s *Service) pullLiveMetrics(ctx context.Context, orgID, routerID uuid.UUID) {
	if s.hub == nil || !s.hub.Enabled() {
		return
	}
	var ip, user, pass string
	var telAt *time.Time
	var plain, keyID string
	var ct, dek []byte
	var ver int
	err := s.pool.QueryRow(ctx, `
		SELECT COALESCE(host(wg_allowed_ip),''), COALESCE(ros_api_user,''), COALESCE(ros_api_password,''),
		       ros_api_password_ciphertext, ros_api_password_dek_wrapped,
		       COALESCE(ros_api_password_kms_key_id,''), COALESCE(ros_api_password_key_version,0),
		       telemetry_at
		FROM routers WHERE id = $1 AND org_id = $2
	`, routerID, orgID).Scan(&ip, &user, &plain, &ct, &dek, &keyID, &ver, &telAt)
	if err != nil || ip == "" {
		return
	}
	if telAt != nil && time.Since(*telAt) < 15*time.Second {
		return
	}
	pass = s.openROSPassword(orgID, plain, ct, dek, keyID, ver)
	if pass == "" {
		return
	}
	if user == "" {
		user = "syntropy-edge"
	}
	res, err := s.hub.FetchResource(ctx, ip, user, pass)
	if err != nil {
		slog.Warn("live router metrics", "router_id", routerID, "ip", ip, "error", err)
		return
	}
	cpu, mem, up, disk := res.CPULoadPct, res.MemoryUsedPct, res.UptimeSec, res.DiskUsedPct
	online := true
	_, _ = s.applyTelemetry(ctx, orgID, routerID, TelemetryInput{
		CPULoadPct: &cpu, MemoryUsedPct: &mem, UptimeSec: &up, DiskUsedPct: &disk, Online: &online,
	})
}

// TelemetryInput is hub/edge reported hardware metrics. OSVersion/BoardName/
// Firmware ride the same beacon (RB-13) so admin can see RouterOS staleness.
type TelemetryInput struct {
	CPULoadPct    *float64 `json:"cpu_load_pct"`
	MemoryUsedPct *float64 `json:"memory_used_pct"`
	UptimeSec     *int64   `json:"uptime_sec"`
	TemperatureC  *float64 `json:"temperature_c"`
	TxBps         *int64   `json:"tx_bps"`
	RxBps         *int64   `json:"rx_bps"`
	DiskUsedPct   *float64 `json:"disk_used_pct"`
	Online        *bool    `json:"online"`
	OSVersion     *string  `json:"os_version"`
	BoardName     *string  `json:"board_name"`
	Firmware      *string  `json:"firmware"`
	// Stage is the EN-16 provisioning beacon ('seeding'|'enrolled'|...). The
	// hub only ever advances its stored stage from a beacon — a stale or
	// replayed beacon can never regress it.
	Stage *string `json:"stage"`
}

// telemetryStage normalizes a beacon stage to the advance-only allow-list
// (EN-16); anything else maps to nil (no stage change).
func telemetryStage(v *string) *string {
	if v == nil {
		return nil
	}
	switch s := telemetryStr(*v); s {
	case "seeding", "enrolled", "hardened", "managed":
		return &s
	default:
		return nil
	}
}

// ReportTelemetry stores last-known hardware telemetry for a router.
func (s *Service) ReportTelemetry(ctx context.Context, orgID, routerID uuid.UUID, role auth.Role, in TelemetryInput) (RouterStatus, error) {
	if !auth.CanWriteOrg(role) {
		return RouterStatus{}, ErrForbidden
	}
	return s.applyTelemetry(ctx, orgID, routerID, in)
}

// ReportEdgeTelemetry is the unauthenticated path used by the router scheduler (path token).
func (s *Service) ReportEdgeTelemetry(ctx context.Context, token string, in TelemetryInput) (RouterStatus, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return RouterStatus{}, ErrNotFound
	}
	var routerID, orgID uuid.UUID
	err := s.pool.QueryRow(ctx, `
		SELECT id, org_id FROM routers WHERE telemetry_token = $1
	`, token).Scan(&routerID, &orgID)
	if errors.Is(err, pgx.ErrNoRows) {
		return RouterStatus{}, ErrNotFound
	}
	if err != nil {
		return RouterStatus{}, err
	}
	// Router-reported telemetry implies the device is alive.
	if in.Online == nil {
		t := true
		in.Online = &t
	}
	return s.applyTelemetry(ctx, orgID, routerID, in)
}

func (s *Service) applyTelemetry(ctx context.Context, orgID, routerID uuid.UUID, in TelemetryInput) (RouterStatus, error) {
	_ = in.Online // online/handshake is owned by SyncHandshakes from `wg show`
	if s.gaps != nil {
		var prev *time.Time
		var uptime *int64
		qerr := s.pool.QueryRow(ctx, `
			SELECT GREATEST(last_handshake_at, telemetry_at), uptime_sec
			FROM routers WHERE id = $1 AND org_id = $2
		`, routerID, orgID).Scan(&prev, &uptime)
		if qerr == nil && prev != nil {
			if err := s.gaps.OpenRecoveredGap(ctx, routerID, *prev, uptime, in.UptimeSec, time.Now().UTC()); err != nil {
				slog.Error("outage gap", "error", err, "router", routerID, "component", "fleet")
			}
		}
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE routers SET
			cpu_load_pct = COALESCE($3, cpu_load_pct),
			memory_used_pct = COALESCE($4, memory_used_pct),
			uptime_sec = COALESCE($5, uptime_sec),
			temperature_c = COALESCE($6, temperature_c),
			tx_bps = COALESCE($7, tx_bps),
			rx_bps = COALESCE($8, rx_bps),
			disk_used_pct = COALESCE($9, disk_used_pct),
			os_version = COALESCE($10, os_version),
			board_name = COALESCE($11, board_name),
			firmware = COALESCE($12, firmware),
			provision_stage = CASE
				WHEN $13::text IS NOT NULL AND stage_rank(provision_stage) < stage_rank($13::text)
				THEN $13::text ELSE provision_stage END,
			stage_updated_at = CASE
				WHEN $13::text IS NOT NULL AND stage_rank(provision_stage) < stage_rank($13::text)
				THEN NOW() ELSE stage_updated_at END,
			telemetry_at = NOW(),
			updated_at = NOW()
		WHERE id = $1 AND org_id = $2
	`, routerID, orgID, in.CPULoadPct, in.MemoryUsedPct, in.UptimeSec, in.TemperatureC, in.TxBps, in.RxBps, in.DiskUsedPct, in.OSVersion, in.BoardName, in.Firmware, telemetryStage(in.Stage))
	if err != nil {
		tag, err = s.pool.Exec(ctx, `
			UPDATE routers SET
				cpu_load_pct = COALESCE($3, cpu_load_pct),
				memory_used_pct = COALESCE($4, memory_used_pct),
				uptime_sec = COALESCE($5, uptime_sec),
				temperature_c = COALESCE($6, temperature_c),
				tx_bps = COALESCE($7, tx_bps),
				rx_bps = COALESCE($8, rx_bps),
				telemetry_at = NOW(),
				updated_at = NOW()
			WHERE id = $1 AND org_id = $2
		`, routerID, orgID, in.CPULoadPct, in.MemoryUsedPct, in.UptimeSec, in.TemperatureC, in.TxBps, in.RxBps)
	}
	if err != nil {
		return RouterStatus{}, err
	}
	if tag.RowsAffected() == 0 {
		return RouterStatus{}, ErrNotFound
	}
	return s.getRouterStatus(ctx, orgID, routerID, false)
}

// EnsureTelemetryToken returns (creating if needed) the router edge telemetry path token.
func (s *Service) EnsureTelemetryToken(ctx context.Context, routerID uuid.UUID) (string, error) {
	var tok *string
	err := s.pool.QueryRow(ctx, `SELECT telemetry_token FROM routers WHERE id = $1`, routerID).Scan(&tok)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	if tok != nil && *tok != "" {
		return *tok, nil
	}
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(b)
	_, err = s.pool.Exec(ctx, `
		UPDATE routers SET telemetry_token = $2, updated_at = NOW() WHERE id = $1
	`, routerID, token)
	return token, err
}

// EnsureROSAPICredentials creates a dedicated API user password for hub metrics pull.
func (s *Service) EnsureROSAPICredentials(ctx context.Context, routerID uuid.UUID) (user, pass string, err error) {
	var orgID uuid.UUID
	var u, p *string
	var ct, dek []byte
	var keyID *string
	var ver *int
	err = s.pool.QueryRow(ctx, `
		SELECT org_id, ros_api_user, ros_api_password,
		       ros_api_password_ciphertext, ros_api_password_dek_wrapped,
		       ros_api_password_kms_key_id, ros_api_password_key_version
		FROM routers WHERE id = $1
	`, routerID).Scan(&orgID, &u, &p, &ct, &dek, &keyID, &ver)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", ErrNotFound
	}
	if err != nil {
		// Columns may be missing on very old DBs mid-migrate
		return "syntropy-edge", "", err
	}
	if u != nil && *u != "" {
		user = *u
	} else {
		user = "syntropy-edge"
	}
	plain := ""
	if p != nil {
		plain = *p
	}
	pass = s.openROSPassword(orgID, plain, ct, dek, derefStr(keyID), derefInt(ver))
	if pass != "" {
		if len(ct) == 0 && plain != "" && s.kms != nil {
			_ = s.storeROSPassword(ctx, routerID, orgID, user, pass)
		}
		return user, pass, nil
	}
	b := make([]byte, 18)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	pass = base64.RawURLEncoding.EncodeToString(b)
	if err := s.storeROSPassword(ctx, routerID, orgID, user, pass); err != nil {
		return "", "", err
	}
	return user, pass, nil
}

func (s *Service) openROSPassword(orgID uuid.UUID, plain string, ct, dek []byte, keyID string, ver int) string {
	if len(ct) > 0 && s.kms != nil {
		pt, err := s.kms.Decrypt(kms.Envelope{
			Ciphertext: ct, DEKWrapped: dek, KeyID: keyID, KeyVersion: ver,
		}, kms.AAD(orgID, kms.PurposeROSAPI))
		if err == nil {
			return string(pt)
		}
	}
	return plain
}

func (s *Service) storeROSPassword(ctx context.Context, routerID, orgID uuid.UUID, user, pass string) error {
	if s.kms == nil {
		_, err := s.pool.Exec(ctx, `
			UPDATE routers SET ros_api_user = $2, ros_api_password = $3, updated_at = NOW() WHERE id = $1
		`, routerID, user, pass)
		return err
	}
	env, err := s.kms.Encrypt([]byte(pass), kms.AAD(orgID, kms.PurposeROSAPI))
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
		UPDATE routers SET
			ros_api_user = $2,
			ros_api_password = NULL,
			ros_api_password_ciphertext = $3,
			ros_api_password_dek_wrapped = $4,
			ros_api_password_kms_key_id = $5,
			ros_api_password_key_version = $6,
			updated_at = NOW()
		WHERE id = $1
	`, routerID, user, env.Ciphertext, env.DEKWrapped, env.KeyID, env.KeyVersion)
	return err
}

func derefStr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func derefInt(n *int) int {
	if n == nil {
		return 0
	}
	return *n
}

// MetricsEnableRSC returns a short script to install API user + push telemetry without full rebootstrap.
func (s *Service) MetricsEnableRSC(ctx context.Context, orgID, routerID uuid.UUID, role auth.Role) (string, error) {
	if !auth.CanWriteOrg(role) {
		return "", ErrForbidden
	}
	r, err := s.GetRouter(ctx, orgID, routerID)
	if err != nil {
		return "", err
	}
	telTok, err := s.EnsureTelemetryToken(ctx, routerID)
	if err != nil {
		return "", err
	}
	user, pass, err := s.EnsureROSAPICredentials(ctx, routerID)
	if err != nil {
		return "", err
	}
	base := s.telemetryBaseURL(telTok)
	var b strings.Builder
	b.WriteString("# Syntropy metrics enable — paste in New Terminal\n")
	fmt.Fprintf(&b, ":do { /user remove [find name=%s] } on-error={}\n", user)
	// Restricted policy group: API + read/write/test/reboot only — no local,
	// telnet, ssh, ftp, password or web (config-push over WG needs nothing more).
	b.WriteString(":do { /user group add name=syntropy-edge policy=read,write,api,test,reboot,!local,!telnet,!ssh,!ftp,!password,!web } on-error={}\n")
	fmt.Fprintf(&b, ":do { /user add name=%s password=\"%s\" group=syntropy-edge comment=syntropy-metrics } on-error={\n", user, pass)
	fmt.Fprintf(&b, "  :do { /user set [find name=%s] password=\"%s\" } on-error={}\n", user, pass)
	b.WriteString("}\n")
	b.WriteString("/ip service set api disabled=no\n")
	b.WriteString(":do { /system script remove [find name=syntropy-telemetry] } on-error={}\n")
	// RB-01/02: single source of truth for the beacon body (bootstrap and this
	// path emit the identical script) and one cert-validation decision. `ftp`
	// is granted because /tool fetch requires it — without it every run died
	// inside on-error={} and the fleet heartbeat was silently dead. EN-10:
	// `policy` dropped (least privilege); POST JSON body; 60s cadence.
	b.WriteString(fmt.Sprintf("/system script add name=syntropy-telemetry owner=admin policy=read,write,test,ftp source=\"%s\"\n", telemetryScriptSource(base, fetchCertCheck(base, s.fetchInsecure, s.edgeCACertURL() != ""))))
	b.WriteString(":do { /system scheduler remove [find name=syntropy-telemetry] } on-error={}\n")
	b.WriteString("/system scheduler add name=syntropy-telemetry interval=60s on-event=syntropy-telemetry start-time=startup\n")
	b.WriteString(":do { /system script run syntropy-telemetry } on-error={}\n")
	_ = r
	return b.String(), nil
}

// MetricsEnableOps is the pushable subset of metrics enable: the 30s telemetry
// scheduler as an inline on-event command. User/group provisioning stays
// bootstrap/zero-touch only (/user and /system/script are deny-by-default).
func (s *Service) MetricsEnableOps(ctx context.Context, routerID uuid.UUID) ([]ConfigOp, error) {
	telTok, err := s.EnsureTelemetryToken(ctx, routerID)
	if err != nil {
		return nil, err
	}
	base := s.telemetryBaseURL(telTok)
	// RB-01: the pushed scheduler variant runs the same beacon body inline
	// (unescaped — a scheduler on-event is a raw command, not a script source)
	// with the same single cert-validation decision (EN-10: 60s cadence).
	onEvent := telemetryOnEventSource(base, fetchCertCheck(base, s.fetchInsecure, s.edgeCACertURL() != ""))
	return []ConfigOp{
		rmWhere("/system/scheduler", map[string]string{"name": "syntropy-telemetry"}),
		addOp("/system/scheduler", map[string]string{
			"name": "syntropy-telemetry", "interval": "60s", "on-event": onEvent,
			"start-time": "startup", "comment": "syntropy",
		}),
	}, nil
}

func (s *Service) telemetryBaseURL(telTok string) string {
	host := hostFromURL(s.portalHost)
	if host == "" || hostOnly(host) == "localhost" {
		host = hostOnly(s.wgEndpoint)
	}
	if host == "" || hostOnly(host) == "localhost" {
		host = hostFromURL(s.apiBase)
	}
	scheme := "https"
	if h := hostOnly(host); h == "" || h == "localhost" || net.ParseIP(h) != nil {
		scheme = "http"
	}
	// Lab: a raw-IP http beacon must carry the API's explicit port or the
	// router's fetch dies on port 80 where nothing listens. Production bases
	// are bare FQDNs behind 443 and are never touched by this.
	if scheme == "http" && !strings.Contains(host, ":") {
		if p := portFromURL(s.apiBase); p != "" && p != "80" {
			host = host + ":" + p
		}
	}
	return scheme + "://" + host + "/v1/edge/telemetry/" + telTok
}

// portFromURL returns the explicit port of a base URL ("" when none).
func portFromURL(u string) string {
	u = strings.TrimPrefix(u, "https://")
	u = strings.TrimPrefix(u, "http://")
	if i := strings.Index(u, "/"); i >= 0 {
		u = u[:i]
	}
	if i := strings.LastIndex(u, ":"); i >= 0 {
		return u[i+1:]
	}
	return ""
}

// PushOutcome reports an attempted one-off op push honestly.
type PushOutcome struct {
	Attempted bool          `json:"attempted"`
	Applied   bool          `json:"applied"`
	Reason    string        `json:"reason,omitempty"`
	Results   []HubOpResult `json:"results,omitempty"`
}

// PushRouterOps pushes typed ops to an online router over WG. When the tunnel
// is down or credentials are unavailable it returns Attempted=false with a
// reason so callers can fall back to zero-touch.
func (s *Service) PushRouterOps(ctx context.Context, orgID, routerID uuid.UUID, role auth.Role, ops []ConfigOp) (PushOutcome, error) {
	// The live router is frozen: no delete or config push from the API.
	if bootstrapFrozen(routerID) {
		return PushOutcome{}, ErrBootstrapFrozen
	}
	if !auth.CanWriteOrg(role) {
		return PushOutcome{}, ErrForbidden
	}
	r, err := s.GetRouter(ctx, orgID, routerID)
	if err != nil {
		return PushOutcome{}, err
	}
	st, err := s.GetRouterStatus(ctx, orgID, routerID)
	if err != nil {
		return PushOutcome{}, err
	}
	out := PushOutcome{}
	if !st.Online || r.WGAllowedIP == nil || !s.hub.Enabled() {
		out.Reason = "router offline or management tunnel unavailable"
		return out, nil
	}
	rosUser, rosPass, credErr := s.EnsureROSAPICredentials(ctx, routerID)
	if credErr != nil || rosPass == "" {
		out.Reason = "router API credentials unavailable for push"
		return out, nil
	}
	if err := ValidateInputChainPlan(ops); err != nil {
		out.Reason = "plan refused: " + err.Error()
		return out, nil
	}
	out.Attempted = true
	res, err := s.hub.ApplyOps(ctx, strings.Split(*r.WGAllowedIP, "/")[0], rosUser, rosPass, ops)
	if err != nil {
		out.Reason = "push failed: " + err.Error()
		return out, nil
	}
	out.Results = res
	for _, pr := range res {
		if !pr.OK {
			out.Reason = fmt.Sprintf("op %d (%s %s) failed: %s", pr.Index, pr.Menu, pr.Action, pr.Error)
			return out, nil
		}
	}
	// hub-agent answers one result per op it ran and stops at the first
	// failure. Fewer results than ops with no failure means ops were never
	// delivered; do not report that as applied.
	if len(res) < len(ops) {
		out.Reason = fmt.Sprintf("hub reported %d of %d ops; the rest were not delivered", len(res), len(ops))
		return out, nil
	}
	out.Applied = true
	return out, nil
}

// TetherEnableRSC returns a short script that blocks Personal Hotspot sharing
// without recreating the hotspot (no session kick).
func (s *Service) TetherEnableRSC(ctx context.Context, orgID, routerID uuid.UUID) (string, error) {
	if _, err := s.GetRouter(ctx, orgID, routerID); err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("# Syntropy single-device — paste in New Terminal\n")
	b.WriteString("# Does not recreate Hotspot. Existing logins stay up.\n")
	WriteSingleDeviceEnforcement(&b, "bridge-syntropy-hs", true)
	b.WriteString(":log info \"SYNTROPY: single-device / anti-tether rules applied\"\n")
	return b.String(), nil
}

// HardeningPackRSC returns the paste-once script closing the 2026-09-26 audit
// findings on routers bootstrapped before v10 (HP-05); the same ops push over
// WG. Paste from the WG terminal or a local console — it restricts Winbox/SSH/
// API to the management sources.
func (s *Service) HardeningPackRSC(ctx context.Context, orgID, routerID uuid.UUID) (string, error) {
	r, err := s.GetRouter(ctx, orgID, routerID)
	if err != nil {
		return "", err
	}
	mgmt := ""
	if r.WGAllowedIP != nil && strings.TrimSpace(*r.WGAllowedIP) != "" {
		mgmt = deriveMgmtSubnet(*r.WGAllowedIP)
	}
	adminUser := ""
	_ = s.pool.QueryRow(ctx, `SELECT router_admin_user FROM routers WHERE id = $1`, routerID).Scan(&adminUser)
	ops := HardeningPackFull(HardeningPackParams{
		MgmtSubnet:  mgmt,
		OOBMgmtCIDR: "192.168.88.0/24",
		HubAddress:  s.hubWGAddress(),
	})
	var b strings.Builder
	b.WriteString("# Syntropy security hardening pack — paste in New Terminal\n")
	b.WriteString("# Adds terminal input drop, guest→WG forward block, side-channel hardening,\n")
	b.WriteString("# service source restriction, guest hygiene, and (when the named admin\n")
	b.WriteString("# credential exists) disables the factory `admin` account. Idempotent.\n")
	b.WriteString(opsToRSC(ops))
	b.WriteString(":log info \"SYNTROPY: security hardening pack applied\"\n")
	return b.String(), nil
}

// RebootRSC returns a paste-once /system reboot script.
func (s *Service) RebootRSC(ctx context.Context, orgID, routerID uuid.UUID) (string, error) {
	if _, err := s.GetRouter(ctx, orgID, routerID); err != nil {
		return "", err
	}
	return RenderRebootRSC(), nil
}

// DeleteRouter hard-deletes a NAS with no entitlements or payment history.
func (s *Service) DeleteRouter(ctx context.Context, orgID, routerID, byUser uuid.UUID, role auth.Role) error {
	// The live router is frozen: no delete or config push from the API.
	if bootstrapFrozen(routerID) {
		return ErrBootstrapFrozen
	}
	if !auth.CanWriteOrg(role) {
		return ErrForbidden
	}
	r, err := s.GetRouter(ctx, orgID, routerID)
	if err != nil {
		return err
	}
	var ents, pays int64
	if err := s.pool.QueryRow(ctx, `
		SELECT
			(SELECT COUNT(*) FROM entitlements WHERE router_id = $1),
			(SELECT COUNT(*) FROM payment_intents WHERE router_id = $1)
	`, routerID).Scan(&ents, &pays); err != nil {
		return err
	}
	force := !CanHardDeleteRouter(ents, pays)
	if force {
		// Settled money (payments / finance contracts) must never be destroyed
		// by a router delete; refuse with a conflict instead of a 500.
		var money int64
		if err := s.pool.QueryRow(ctx, `
			SELECT
				(SELECT COUNT(*) FROM payments p JOIN payment_intents pi ON pi.id = p.intent_id WHERE pi.router_id = $1) +
				(SELECT COUNT(*) FROM finance_contracts fc JOIN entitlements e ON e.id = fc.entitlement_id WHERE e.router_id = $1)
		`, routerID).Scan(&money); err != nil {
			return err
		}
		if money > 0 {
			return ErrConflict
		}
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if force {
		// Force-cascade inside one transaction so a failure cannot leave the
		// router half-deleted. Redeemed vouchers keep their status/history but
		// drop the link to the entitlement being removed.
		for _, q := range []string{
			`UPDATE vouchers SET redeemed_entitlement_id = NULL WHERE redeemed_entitlement_id IN (SELECT id FROM entitlements WHERE router_id = $1)`,
			`UPDATE devices SET entitlement_id = NULL WHERE entitlement_id IN (SELECT id FROM entitlements WHERE router_id = $1)`,
			`DELETE FROM session_bindings WHERE nas_id = $1`,
			`DELETE FROM customer_claims WHERE intent_id IN (SELECT id FROM payment_intents WHERE router_id = $1)`,
			`DELETE FROM entitlements WHERE router_id = $1`,
			`DELETE FROM payment_intents WHERE router_id = $1`,
		} {
			if _, err := tx.Exec(ctx, q, routerID); err != nil {
				return err
			}
		}
	}
	tag, err := tx.Exec(ctx, `DELETE FROM routers WHERE id = $1 AND org_id = $2`, routerID, orgID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	s.cleanupDeletedRouter(ctx, orgID, routerID)
	s.enqueueSiteNASRefresh(ctx, orgID, r.SiteID)
	// Recorded after the delete succeeded; the router row is gone, so the
	// audit metadata is the only surviving record of what was removed.
	auditlog.RecordStandalone(ctx, s.pool, auditlog.Event{
		OrgID:       &orgID,
		ActorUserID: &byUser,
		Action:      "router.delete",
		EntityType:  "router",
		EntityID:    &routerID,
		Metadata: map[string]any{
			"name":          r.Name,
			"portal_slug":   r.PortalSlug,
			"force_cascade": force,
		},
	})
	return nil
}

// SyncRouterMetrics pulls live metrics from hub-agent → RouterOS API for online peers.
func (s *Service) SyncRouterMetrics(ctx context.Context) (updated int, err error) {
	if s.hub == nil || !s.hub.Enabled() {
		return 0, nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, org_id, host(wg_allowed_ip)::text, COALESCE(ros_api_user,''), COALESCE(ros_api_password,''),
		       ros_api_password_ciphertext, ros_api_password_dek_wrapped,
		       COALESCE(ros_api_password_kms_key_id,''), COALESCE(ros_api_password_key_version,0)
		FROM routers
		WHERE wg_allowed_ip IS NOT NULL
		  AND (
		    (ros_api_password IS NOT NULL AND ros_api_password <> '')
		    OR ros_api_password_ciphertext IS NOT NULL
		  )
	`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, orgID uuid.UUID
		var ip, user, plain, keyID string
		var ct, dek []byte
		var ver int
		if err := rows.Scan(&id, &orgID, &ip, &user, &plain, &ct, &dek, &keyID, &ver); err != nil {
			return updated, err
		}
		pass := s.openROSPassword(orgID, plain, ct, dek, keyID, ver)
		if ip == "" || pass == "" {
			continue
		}
		if user == "" {
			user = "syntropy-edge"
		}
		res, err := s.hub.FetchResource(ctx, ip, user, pass)
		if err != nil {
			continue
		}
		cpu := res.CPULoadPct
		mem := res.MemoryUsedPct
		up := res.UptimeSec
		disk := res.DiskUsedPct
		online := true
		if _, e := s.applyTelemetry(ctx, orgID, id, TelemetryInput{
			CPULoadPct: &cpu, MemoryUsedPct: &mem, UptimeSec: &up, DiskUsedPct: &disk, Online: &online,
		}); e == nil {
			updated++
		}
	}
	return updated, rows.Err()
}

// CreateRouterRequest is POST /v1/routers body.
type CreateRouterRequest struct {
	SiteID              uuid.UUID
	Name                string
	PortalSlug          string
	EnforcementMode     string
	HotspotLoginBaseURL string
}

// CreateRouter creates a router with unique nas_identifier.
func (s *Service) CreateRouter(ctx context.Context, orgID, byUser uuid.UUID, role auth.Role, req CreateRouterRequest) (Router, error) {
	if !auth.CanWriteOrg(role) {
		return Router{}, ErrForbidden
	}
	if req.Name == "" || req.SiteID == uuid.Nil || req.PortalSlug == "" {
		return Router{}, ErrInvalidInput
	}
	if !portalSlugRE.MatchString(req.PortalSlug) {
		return Router{}, fmt.Errorf("%w: invalid portal_slug", ErrInvalidInput)
	}
	mode := req.EnforcementMode
	if mode == "" {
		mode = "radius"
	}
	if mode != "radius" && mode != "socket" {
		return Router{}, ErrInvalidInput
	}
	if err := s.gate(ctx, orgID, platformbilling.ActNewRouter); err != nil {
		return Router{}, err
	}

	// Ensure site belongs to org
	var siteOrg uuid.UUID
	err := s.pool.QueryRow(ctx, `SELECT org_id FROM sites WHERE id = $1`, req.SiteID).Scan(&siteOrg)
	if errors.Is(err, pgx.ErrNoRows) {
		return Router{}, ErrNotFound
	}
	if err != nil {
		return Router{}, err
	}
	if siteOrg != orgID {
		return Router{}, ErrForbidden
	}

	id := uuid.New()
	nasID := fmt.Sprintf("syn-%s", strings.ReplaceAll(id.String()[:12], "-", ""))

	var hotspot *string
	if req.HotspotLoginBaseURL != "" {
		hotspot = &req.HotspotLoginBaseURL
	}

	var r Router
	err = s.pool.QueryRow(ctx, `
		INSERT INTO routers (id, org_id, site_id, name, portal_slug, nas_identifier, enforcement_mode, hotspot_login_base_url)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		RETURNING id, org_id, site_id, name, portal_slug, nas_identifier, enforcement_mode, hotspot_login_base_url,
		          wg_public_key, wg_allowed_ip::text, status, last_handshake_at, created_at, updated_at
	`, id, orgID, req.SiteID, req.Name, req.PortalSlug, nasID, mode, hotspot).Scan(
		&r.ID, &r.OrgID, &r.SiteID, &r.Name, &r.PortalSlug, &r.NasIdentifier, &r.EnforcementMode, &r.HotspotLoginBaseURL,
		&r.WGPublicKey, &r.WGAllowedIP, &r.Status, &r.LastHandshakeAt, &r.CreatedAt, &r.UpdatedAt,
	)
	if err != nil {
		if strings.Contains(err.Error(), "unique") || strings.Contains(err.Error(), "duplicate") {
			return Router{}, ErrConflict
		}
		return Router{}, err
	}
	s.enqueueSiteNASRefresh(ctx, orgID, r.SiteID)
	auditlog.RecordStandalone(ctx, s.pool, auditlog.Event{
		OrgID:       &orgID,
		ActorUserID: &byUser,
		Action:      "router.create",
		EntityType:  "router",
		EntityID:    &id,
		Metadata: map[string]any{
			"name":             req.Name,
			"portal_slug":      req.PortalSlug,
			"site_id":          req.SiteID,
			"nas_identifier":   nasID,
			"enforcement_mode": mode,
		},
	})
	return r, nil
}

// ListRouters lists routers, optional site filter.
func (s *Service) ListRouters(ctx context.Context, orgID uuid.UUID, siteID *uuid.UUID) ([]Router, error) {
	q := `
		SELECT id, org_id, site_id, name, portal_slug, nas_identifier, enforcement_mode, hotspot_login_base_url,
		       wg_public_key, wg_allowed_ip::text, status, last_handshake_at, created_at, updated_at
		FROM routers WHERE org_id = $1`
	args := []any{orgID}
	if siteID != nil {
		q += ` AND site_id = $2`
		args = append(args, *siteID)
	}
	q += ` ORDER BY name`
	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Router
	for rows.Next() {
		var r Router
		if err := rows.Scan(&r.ID, &r.OrgID, &r.SiteID, &r.Name, &r.PortalSlug, &r.NasIdentifier, &r.EnforcementMode, &r.HotspotLoginBaseURL,
			&r.WGPublicKey, &r.WGAllowedIP, &r.Status, &r.LastHandshakeAt, &r.CreatedAt, &r.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// GetRouter loads one router for org.
func (s *Service) GetRouter(ctx context.Context, orgID, routerID uuid.UUID) (Router, error) {
	var r Router
	err := s.pool.QueryRow(ctx, `
		SELECT id, org_id, site_id, name, portal_slug, nas_identifier, enforcement_mode, hotspot_login_base_url,
		       wg_public_key, wg_allowed_ip::text, status, last_handshake_at, created_at, updated_at,
		       location, description, hotspot_dns_name, COALESCE(wan_interface, 'ether1'),
		       COALESCE(setup_state, 'draft'), COALESCE(allow_offline_config, false),
		       desired_network_config, last_apply_report, bootstrap_mode, setup_completed_at,
		       last_interfaces, last_interfaces_at
		FROM routers WHERE id = $1 AND org_id = $2
	`, routerID, orgID).Scan(
		&r.ID, &r.OrgID, &r.SiteID, &r.Name, &r.PortalSlug, &r.NasIdentifier, &r.EnforcementMode, &r.HotspotLoginBaseURL,
		&r.WGPublicKey, &r.WGAllowedIP, &r.Status, &r.LastHandshakeAt, &r.CreatedAt, &r.UpdatedAt,
		&r.Location, &r.Description, &r.HotspotDNSName, &r.WANInterface,
		&r.SetupState, &r.AllowOfflineConfig,
		&r.DesiredNetworkConfig, &r.LastApplyReportRaw, &r.BootstrapMode, &r.SetupCompletedAt,
		&r.LastInterfaces, &r.LastInterfacesAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Router{}, ErrNotFound
	}
	if err != nil {
		return Router{}, err
	}
	r.LastApplyReport = decodeApplyReport(r.LastApplyReportRaw)
	r.AntiSharing = AntiSharingEnabled(r.DesiredNetworkConfig)
	return r, nil
}

// BootstrapResult is one-time secret bundle.
type BootstrapResult struct {
	RouterID            uuid.UUID     `json:"router_id"`
	NasIdentifier       string        `json:"nas_identifier"`
	PortalSlug          string        `json:"portal_slug"`
	Mode                BootstrapMode `json:"mode"`
	RSC                 string        `json:"rsc"`
	WireGuard           WGOnce        `json:"wireguard"`
	Radius              RadiusOnce    `json:"radius"`
	HotspotLoginBaseURL *string       `json:"hotspot_login_base_url,omitempty"`
	SecretsDelivered    bool          `json:"secrets_delivered"`
	AdminUser           string        `json:"admin_user,omitempty"` // RB-08: named router admin (password rides the .rsc once)
	Sections            []string      `json:"sections,omitempty"`
	Ports               []string      `json:"ports,omitempty"`
	Checklist           []string      `json:"checklist,omitempty"`
	Warnings            []string      `json:"warnings"`
	// Enrollment carries the single-use token + expiry for seed-mode boots
	// (EN-15): the token is already embedded in the rendered seed script; the
	// UI surfaces the countdown and the reissue affordance.
	Enrollment *EnrollIssue `json:"enrollment,omitempty"`
	// PortMap is the resolved physical port truth (UI-04/EN-04): the same
	// values the script's footer prints, so the install UI can never
	// contradict the artifact.
	PortMap *BootstrapPortMap `json:"port_map,omitempty"`
	// Zero-touch: paste into RouterOS New Terminal (WAN/DNS + fetch + import)
	ZeroTouch    *ZeroTouchBundle `json:"zero_touch,omitempty"`
	ArtifactID   *uuid.UUID       `json:"artifact_id,omitempty"`
	DownloadURL  string           `json:"download_url,omitempty"`
	ExpiresAt    *time.Time       `json:"expires_at,omitempty"`
	MaxDownloads int              `json:"max_downloads,omitempty"`
}

// BootstrapPortMap is the resolved port layout the install UI prints
// (EN-04/UI-04): WAN uplink, the OOB management port, and the customer
// hotspot bridge ports. OOB is empty when the board had no spare port.
type BootstrapPortMap struct {
	Wan     string   `json:"wan"`
	OOB     string   `json:"oob,omitempty"`
	Hotspot []string `json:"hotspot,omitempty"`
}

// portMapFor resolves the physical port layout for the response (nil for
// vpn_only boards, which have no hotspot bridge layout). Values are the same
// ones the render's footer prints — single source of truth for field wiring.
func portMapFor(mode BootstrapMode, wan, mgmtPort string, bridgePorts []string) *BootstrapPortMap {
	if mode == BootstrapModeVPNOnly {
		return nil
	}
	hotspot := filterBridgePorts(bridgePorts, wan)
	if hotspot == nil {
		hotspot = []string{}
	}
	return &BootstrapPortMap{Wan: wan, OOB: mgmtPort, Hotspot: hotspot}
}

// ZeroTouchBundle is the RouterOS paste script + short fetch script.
type ZeroTouchBundle struct {
	// Command is the New Terminal script (WAN DHCP + DNS, fetch, /import verbose=no).
	Command string `json:"command"`
	// FetchOnly downloads the .rsc without importing (safe preview on router).
	FetchOnly string `json:"fetch_only"`
	// URL is the HTTPS endpoint the router will hit.
	URL string `json:"url"`
	// ExpiresAt ISO time when the link stops working.
	ExpiresAt time.Time `json:"expires_at"`
}

// BootstrapOptions customizes script generation.
type BootstrapOptions struct {
	Mode   BootstrapMode
	Rotate bool // force new WG keys + re-show secrets
	// RadiusOverWG binds RADIUS Auth/Acct src-address to the WG tunnel IP.
	// applyTierARadius turns it on when the peer address exists.
	RadiusOverWG bool
	// Optional Phase-A complete-site-kit params
	WANInterface    string
	HotspotDNSName  string
	HSGatewayCIDR   string
	HSPoolRanges    string
	BridgePorts     []string
	CompleteSiteKit bool
	WifiEnabled     bool
	WifiSSID        string
	WifiIface       string
	// MgmtPort reserves one Ethernet port for out-of-band management
	// (bridge-syntropy-mgmt, 192.168.88.0/24). Empty = auto-pick the lowest
	// unassigned etherN. WifiCountry overrides the wifi regulatory country.
	MgmtPort    string
	WifiCountry string
}

// WGOnce is one-time WG material.
type WGOnce struct {
	PrivateKeyOnce      string `json:"private_key_once"`
	PublicKey           string `json:"public_key"`
	Endpoint            string `json:"endpoint"`
	AllowedIP           string `json:"allowed_ip"`
	PersistentKeepalive int    `json:"persistent_keepalive"`
}

// RadiusOnce is one-time RADIUS client secret.
type RadiusOnce struct {
	Server        string `json:"server"`
	AuthPort      int    `json:"auth_port"`
	AcctPort      int    `json:"acct_port"`
	SecretOnce    string `json:"secret_once"`
	NasIdentifier string `json:"nas_identifier"`
}

// Bootstrap generates keys, materializes NAS, returns .rsc (secrets once unless rotate).
func (s *Service) Bootstrap(ctx context.Context, orgID, routerID, actor uuid.UUID, role auth.Role, opts BootstrapOptions) (BootstrapResult, error) {
	if bootstrapFrozen(routerID) {
		return BootstrapResult{}, ErrBootstrapFrozen
	}
	if !auth.CanWriteOrg(role) {
		return BootstrapResult{}, ErrForbidden
	}
	if err := s.requireOrgActive(ctx, orgID); err != nil {
		return BootstrapResult{}, err
	}
	if err := s.gate(ctx, orgID, platformbilling.ActEnroll); err != nil {
		return BootstrapResult{}, err
	}
	if opts.Mode == "" {
		opts.Mode = BootstrapModeFull
	}
	if opts.Mode != BootstrapModeFull && opts.Mode != BootstrapModeVPNOnly && opts.Mode != BootstrapModeSeed {
		return BootstrapResult{}, fmt.Errorf("%w: mode must be full, vpn_only or seed", ErrInvalidInput)
	}
	r, err := s.GetRouter(ctx, orgID, routerID)
	if err != nil {
		return BootstrapResult{}, err
	}

	// EN-15: the seed profile never touches key material or peer state here —
	// the device generates its own keypair and enrolls (EnrollEdge does the
	// peer/IP/credential work with the same IP-stability contract).
	if opts.Mode == BootstrapModeSeed {
		return s.bootstrapSeed(ctx, orgID, routerID, actor, opts)
	}

	// Prior delivery timestamp
	var deliveredAt *time.Time
	_ = s.pool.QueryRow(ctx, `
		SELECT bootstrap_secrets_delivered_at FROM routers WHERE id = $1 AND org_id = $2
	`, routerID, orgID).Scan(&deliveredAt)
	secretsAlreadyDelivered := deliveredAt != nil && !opts.Rotate

	// Decrypt org RADIUS secret (plaintext for FR nas dual-store + once display)
	var ct, dek []byte
	var keyID string
	var keyVer int
	err = s.pool.QueryRow(ctx, `
		SELECT radius_secret_ciphertext, radius_secret_dek_wrapped, radius_secret_kms_key_id, radius_secret_key_version
		FROM organizations WHERE id = $1
	`, orgID).Scan(&ct, &dek, &keyID, &keyVer)
	if err != nil {
		return BootstrapResult{}, err
	}
	if len(ct) == 0 {
		return BootstrapResult{}, fmt.Errorf("%w: org radius secret missing", ErrInvalidInput)
	}
	secretBytes, err := s.kms.Decrypt(kms.Envelope{Ciphertext: ct, DEKWrapped: dek, KeyID: keyID, KeyVersion: keyVer}, kms.AAD(orgID, kms.PurposeRadiusSecret))
	if err != nil {
		return BootstrapResult{}, err
	}
	// ShouldUsePlatformRADIUS is not a tier. A new script gets the org secret.
	radiusSecret := orgRADIUSSecret(secretBytes)

	// Stage-2 inventory required unless lab fallback enabled
	var (
		profHost, profWGKey, profRadius, profSubnet *string
		profWGPort, profAuth, profAcct              *int
		profStatus                                  string
		profReady                                   bool
	)
	err = s.pool.QueryRow(ctx, `
		SELECT status, wg_endpoint_host, wg_endpoint_port, wg_hub_public_key,
		       radius_host, radius_auth_port, radius_acct_port, wg_subnet::text
		FROM org_network_profiles WHERE org_id = $1
	`, orgID).Scan(&profStatus, &profHost, &profWGPort, &profWGKey, &profRadius, &profAuth, &profAcct, &profSubnet)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return BootstrapResult{}, err
	}
	profReady = profStatus == "ready" && profHost != nil && *profHost != "" &&
		profWGKey != nil && *profWGKey != "" && profRadius != nil && *profRadius != ""
	if !profReady && !s.bootstrapAllowEnvFallback {
		return BootstrapResult{}, fmt.Errorf("%w: complete organization provisioning first (org_network_profiles not ready)", ErrEdgeNotReady)
	}

	var privB64, pubB64, allowedIP string
	// Private key is not stored after first issue. Re-export without rotate cannot
	// re-emit it — tunnel will never come up if the first import failed.
	// Auto-rotate when not yet online so re-generate always yields a working .rsc.
	routerOnline := r.Status == "online"
	if secretsAlreadyDelivered && !opts.Rotate && !routerOnline {
		opts.Rotate = true
	}
	includeSecrets := !secretsAlreadyDelivered || opts.Rotate
	// After rotate, treat as fresh key material path
	if opts.Rotate {
		secretsAlreadyDelivered = false
		includeSecrets = true
	}
	// EN-02 (audit SYN-01): a keyless render for a router that is NOT online
	// would be a dead-end artifact — no WG key, and management lives only on
	// the tunnel. The auto-rotate above makes this unreachable; the check is
	// the belt-and-braces guard the audit asked for.
	if !includeSecrets && !routerOnline {
		return BootstrapResult{}, fmt.Errorf("%w: refusing a keyless re-export for a router that is not Online - pass rotate=true so a working script is issued", ErrInvalidInput)
	}

	if secretsAlreadyDelivered && !includeSecrets {
		// Re-export non-secret script using existing peer material (online routers only)
		if r.WGPublicKey != nil {
			pubB64 = *r.WGPublicKey
		}
		if r.WGAllowedIP != nil {
			allowedIP = *r.WGAllowedIP
			if !strings.Contains(allowedIP, "/") {
				allowedIP += "/32"
			}
		}
		if allowedIP == "" {
			return BootstrapResult{}, fmt.Errorf("%w: router missing WG assignment; pass rotate=true", ErrInvalidInput)
		}
		privB64 = "" // never re-emit once online without rotate
	} else {
		// WireGuard keypair (curve25519)
		var priv [32]byte
		if _, err := rand.Read(priv[:]); err != nil {
			return BootstrapResult{}, err
		}
		priv[0] &= 248
		priv[31] &= 127
		priv[31] |= 64
		var pub [32]byte
		curve25519.ScalarBaseMult(&pub, &priv)
		privB64 = base64.StdEncoding.EncodeToString(priv[:])
		pubB64 = base64.StdEncoding.EncodeToString(pub[:])

		// EN-03 (audit SYN-02): rotation keeps the router's existing tunnel IP —
		// FreeRADIUS, the CoA pin and session_bindings all key off it, and two
		// artifacts for one router must never disagree on it. Only a router
		// with no assignment yet allocates a fresh octet.
		if allowedIP == "" && r.WGAllowedIP != nil && strings.TrimSpace(*r.WGAllowedIP) != "" {
			allowedIP = *r.WGAllowedIP
			if !strings.Contains(allowedIP, "/") {
				allowedIP += "/32"
			}
		}
		// IP is allocated inside the bootstrap TX so AllowedIP uniqueness holds.
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return BootstrapResult{}, err
	}
	defer tx.Rollback(ctx)

	if includeSecrets {
		if allowedIP == "" {
			base := s.wgSubnetBase
			if profReady && profSubnet != nil && *profSubnet != "" {
				if b := subnetBase24(*profSubnet); b != "" {
					base = b
				}
			}
			allowedIP, err = s.allocatePeerIPTx(ctx, tx, base)
			if err != nil {
				return BootstrapResult{}, err
			}
		}
		ipOnly := strings.Split(allowedIP, "/")[0]
		_, err = tx.Exec(ctx, `
			UPDATE routers SET wg_public_key = $2, wg_allowed_ip = $3::inet, status = 'pending',
				bootstrap_mode = $4, bootstrap_secrets_delivered_at = NOW(), updated_at = NOW()
			WHERE id = $1
		`, routerID, pubB64, ipOnly, string(opts.Mode))
		if err != nil {
			return BootstrapResult{}, err
		}
		// RB follow-up (bench-verified 2026-10-05): every rotate changes the
		// router's tunnel IP — live session_bindings keep the OLD
		// wg_coa_target_ip and every later CoA (kick/revoke/data-exhaust) is
		// encrypted toward a dead peer and silently lost. Refresh them in the
		// same transaction as the IP assignment.
		if _, err := tx.Exec(ctx, `
			UPDATE session_bindings SET wg_coa_target_ip = $2::inet, updated_at = NOW()
			WHERE nas_id = $1 AND wg_coa_target_ip IS DISTINCT FROM $2::inet
		`, routerID, ipOnly); err != nil {
			return BootstrapResult{}, err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO wg_peers (router_id, org_id, public_key, allowed_ip, endpoint, persistent_keepalive)
			VALUES ($1,$2,$3,$4::inet,$5,25)
			ON CONFLICT (router_id) DO UPDATE SET
				public_key = EXCLUDED.public_key,
				allowed_ip = EXCLUDED.allowed_ip,
				endpoint = EXCLUDED.endpoint,
				updated_at = NOW()
		`, routerID, orgID, pubB64, ipOnly, s.wgEndpoint)
		if err != nil {
			return BootstrapResult{}, err
		}
	} else {
		_, _ = tx.Exec(ctx, `
			UPDATE routers SET bootstrap_mode = $2, updated_at = NOW() WHERE id = $1
		`, routerID, string(opts.Mode))
	}

	// Catch-all stays on s.radiusSecret. The tier-A row stores the org secret
	// and does not delete 0.0.0.0/0. Both commit before the script is returned.
	if err := s.writePlatformCatchAll(ctx, tx); err != nil {
		return BootstrapResult{}, err
	}
	if err := s.upsertTierANAS(ctx, tx, orgID, routerID, allowedIP, r.NasIdentifier, radiusSecret); err != nil {
		return BootstrapResult{}, err
	}

	_, _ = tx.Exec(ctx, `
		INSERT INTO audit_logs (org_id, actor_user_id, actor_type, action, entity_type, entity_id, metadata)
		VALUES ($1,$2,'user','router.bootstrap','router',$3,$4::jsonb)
	`, orgID, actor, routerID, fmt.Sprintf(`{"mode":%q,"rotate":%v,"secrets":%v}`, opts.Mode, opts.Rotate, includeSecrets))

	if err := tx.Commit(ctx); err != nil {
		return BootstrapResult{}, err
	}

	// Always register/update the hub peer so the tunnel can complete even on re-export.
	// includeSecrets only gates whether the private key is re-emitted in the .rsc.
	// Peer registration MUST succeed for the tunnel to come up — surface failures loudly.
	var hubPeerErr error
	if pubB64 != "" && allowedIP != "" {
		if s.hub == nil || !s.hub.Enabled() {
			hubPeerErr = fmt.Errorf("hub-agent not configured (SYNTROPY_HUB_AGENT_BASE_URL)")
		} else if err := s.hub.UpsertPeer(ctx, pubB64, allowedIP, routerID.String(), orgID.String()); err != nil {
			hubPeerErr = err
		} else {
			// Rotate cleanup (bench-verified 2026-10-05): every rotate mints a
			// new keypair + tunnel IP; superseded hub peers kept answering for
			// dead tunnels (26 accumulated on the bench) and poisoned CoA
			// delivery. Drop this router's peers whose key is not the current one.
			go func(routerID, currentKey string, hub *HubClient) {
				pctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				peers, err := hub.ListStorePeers(pctx)
				if err != nil {
					slog.Warn("stale peer prune skipped", "error", err, "component", "fleet")
					return
				}
				for _, peer := range peers {
					if peer.RouterID != routerID || peer.PublicKey == currentKey {
						continue
					}
					if err := hub.RemovePeer(pctx, peer.PublicKey); err != nil {
						slog.Warn("stale peer prune", "error", err, "component", "fleet")
						continue
					}
					slog.Info("stale hub peer pruned", "public_key", peer.PublicKey, "allowed_ip", peer.AllowedIP, "component", "fleet")
				}
			}(routerID.String(), pubB64, s.hub)
		}
	}

	hubPub := strings.TrimSpace(s.wgHubPublicKey)
	if !usableHubPublicKey(hubPub) {
		hubPub = ""
	}
	radiusHost := s.radiusHost
	wgEndpoint := s.wgEndpoint
	authPort := s.radiusAuthPort
	if authPort == 0 {
		authPort = 1812
	}
	acctPort := s.radiusAcctPort
	if acctPort == 0 {
		acctPort = 1813
	}
	// Prefer org_network_profiles (written by Stage-2 onboarding)
	if profReady {
		if profHost != nil && *profHost != "" {
			port := 51820
			if profWGPort != nil && *profWGPort > 0 {
				port = *profWGPort
			}
			wgEndpoint = fmt.Sprintf("%s:%d", *profHost, port)
		}
		if hubPub == "" && profWGKey != nil && usableHubPublicKey(*profWGKey) {
			hubPub = strings.TrimSpace(*profWGKey)
		}
		// A real env key wins over a stored profile key and is written back.
		if sysKey := strings.TrimSpace(s.wgHubPublicKey); usableHubPublicKey(sysKey) {
			if profWGKey == nil || strings.TrimSpace(*profWGKey) != sysKey {
				hubPub = sysKey
				_, _ = s.pool.Exec(ctx, `
					UPDATE org_network_profiles
					SET wg_hub_public_key = $2, updated_at = NOW()
					WHERE org_id = $1
				`, orgID, sysKey)
			}
		}
		if profRadius != nil && *profRadius != "" {
			radiusHost = *profRadius
		}
		if profAuth != nil && *profAuth > 0 {
			authPort = *profAuth
		}
		if profAcct != nil && *profAcct > 0 {
			acctPort = *profAcct
		}
	}
	// The WireGuard container owns the key. Env and the stored profile stay as
	// overrides; an empty env reads the live key from hub-agent.
	if !usableHubPublicKey(hubPub) && s.hub != nil && s.hub.Enabled() {
		if key, err := s.hub.HubPublicKey(ctx); err == nil && usableHubPublicKey(key) {
			hubPub = key
			_, _ = s.pool.Exec(ctx, `
				UPDATE org_network_profiles
				SET wg_hub_public_key = $2, updated_at = NOW()
				WHERE org_id = $1
			`, orgID, key)
		}
	}

	wgIP := strings.Split(allowedIP, "/")[0]
	portalHost := hostFromURL(s.portalHost)
	apiHost := hostFromURL(s.apiBase)

	// Mgmt subnet for peer allowed-address (never the local /32). Match hub /24.
	mgmtSubnet := s.wgSubnetBase + ".0/24"
	if profSubnet != nil && *profSubnet != "" {
		mgmtSubnet = deriveMgmtSubnet(*profSubnet)
		if strings.Contains(*profSubnet, "/") {
			// Prefer explicit profile CIDR when it is a network (e.g. 10.0.0.0/24)
			if _, _, err := net.ParseCIDR(*profSubnet); err == nil && strings.HasSuffix(*profSubnet, ".0/24") {
				mgmtSubnet = *profSubnet
			}
		}
	} else if strings.Count(s.wgSubnetBase, ".") == 2 {
		// wgSubnetBase is like "10.0.0" → "10.0.0.0/24"
		mgmtSubnet = s.wgSubnetBase + ".0/24"
	}

	wan := opts.WANInterface
	if wan == "" {
		wan = r.WANInterface
	}
	if wan == "" {
		wan = "ether1"
	}
	hsDNS := opts.HotspotDNSName
	if hsDNS == "" && r.HotspotDNSName != nil {
		hsDNS = *r.HotspotDNSName
	}
	// Keep the DB in sync with the router script default (rsc.go dns-name) so the
	// portal can always resolve a NAS login fallback (http://login.hotspot/login).
	if strings.TrimSpace(hsDNS) == "" {
		hsDNS = DefaultHotspotDNSName
	}
	bridgePorts := opts.BridgePorts
	if !opts.CompleteSiteKit {
		// Safe default: do not attach ports unless operator opted into complete kit
		bridgePorts = nil
	}
	// Reserve an out-of-band management port: the lowest etherN that is neither
	// WAN nor a customer hotspot port. The 2026-10-05 field incident showed a
	// portless mgmt bridge strands the operator the moment tunnel management
	// breaks — this port is the physical lifeline (192.168.88.1 Winbox).
	mgmtPort := strings.TrimSpace(opts.MgmtPort)
	if mgmtPort == "" {
		taken := map[string]bool{wan: true}
		for _, p := range bridgePorts {
			taken[strings.TrimSpace(p)] = true
		}
		for i := 2; i <= 32; i++ {
			cand := fmt.Sprintf("ether%d", i)
			if !taken[cand] {
				mgmtPort = cand
				break
			}
		}
	}

	// Persist setup + identity hints used by script
	_, _ = s.pool.Exec(ctx, `
		UPDATE routers SET
			setup_state = $2,
			wan_interface = $3,
			hotspot_dns_name = COALESCE(NULLIF($4, ''), hotspot_dns_name),
			updated_at = NOW()
		WHERE id = $1
	`, routerID, string(SetupBootstrapIssued), wan, hsDNS)

	radiusHost = strings.TrimSpace(radiusHost)

	// Device-verified (L009UiGS, ROS 7.24.4, 2026-10-04): /radius add rejects
	// hostnames outright ("invalid or unexpected argument base") — only IP
	// literals are accepted. Resolve at generation time; on failure keep the
	// hostname but flag it loudly so the operator fixes the env before import.
	radiusHostResolved := radiusHost
	if radiusHost != "" && net.ParseIP(radiusHost) == nil {
		if ips, err := net.LookupHost(radiusHost); err == nil {
			for _, ip := range ips {
				if v4 := net.ParseIP(ip).To4(); v4 != nil {
					radiusHostResolved = v4.String()
					break
				}
			}
		}
	}

	telTok, _ := s.EnsureTelemetryToken(ctx, routerID)
	telemetryURL := ""
	if telTok != "" {
		// HP-09/RB-01: one shared builder — HTTPS for public FQDNs, http with
		// the API's explicit port for raw-IP/lab hosts.
		telemetryURL = s.telemetryBaseURL(telTok)
	}
	rosUser, rosPass, _ := s.EnsureROSAPICredentials(ctx, routerID)
	// HP-16: per-router MAC-auth password enables hotspot login-by=mac for
	// registered devices; empty (KMS failure) keeps MAC auth off (portal only).
	macAuthPass, _ := s.EnsureMACAuthPassword(ctx, orgID, routerID)
	// RB-08: named router admin. Generated once; the plaintext rides the
	// bootstrap only on first issue (includeSecrets), like the WG key.
	adminUser, adminPass, adminErr := s.EnsureRouterAdminCredential(ctx, orgID, routerID)
	hubAddr := s.hubWGAddress()

	// Build the parameter struct ONCE, then validate and render that same value.
	// The old shape validated a hand-picked subset and rendered a second,
	// fully-populated literal, so fields added later (WifiIface, BridgeName,
	// the secrets) reached the router unvalidated (audit MT-03).
	syslogHost := ""
	if s.syslogEnabled && hubAddr != "" {
		syslogHost = hubAddr
	}
	apUplinks, err := s.listAccessPointUplinks(ctx, orgID, routerID)
	if err != nil {
		return BootstrapResult{}, err
	}
	params := BootstrapParams{
		NasIdentifier:       r.NasIdentifier,
		PortalSlug:          r.PortalSlug,
		RouterID:            r.ID.String(),
		Mode:                opts.Mode,
		RadiusHost:          radiusHostResolved,
		RadiusSecret:        radiusSecret, // org secret, re-exportable; not the platform secret
		RadiusAuthPort:      authPort,
		RadiusAcctPort:      acctPort,
		RadiusSrcAddress:    wgIP,
		RadiusOverWG:        opts.RadiusOverWG,
		WGPrivateKey:        privB64,
		WGPublicKey:         pubB64,
		WGEndpoint:          wgEndpoint,
		WGAllowedIP:         allowedIP,
		WGPeerAllowed:       mgmtSubnet,
		WGHubPublicKey:      hubPub,
		WGHubAddress:        hubAddr,
		SyslogHost:          syslogHost,
		AdminUser:           adminUser,
		PortalHost:          portalHost,
		APIHost:             apiHost,
		PersistentKeepalive: 25,
		IncludeSecrets:      includeSecrets, // WG private key only once
		InsecureFetch:       s.fetchInsecure,
		EdgeCACertURL:       s.edgeCACertURL(), // EN-01: empty = no CA configured
		AntiSharing:         AntiSharingEnabled(r.DesiredNetworkConfig),
		MacAuthPassword:     macAuthPass,
		WANInterface:        wan,
		HSGatewayCIDR:       opts.HSGatewayCIDR,
		HSPoolRanges:        opts.HSPoolRanges,
		LocalMgmtCIDR:       "192.168.88.0/24",
		HotspotDNSName:      hsDNS,
		BridgePorts:         bridgePorts,
		APUplinks:           apUplinks,
		MgmtPort:            mgmtPort,
		WifiEnabled:         opts.WifiEnabled,
		WifiSSID:            opts.WifiSSID,
		WifiIface:           opts.WifiIface,
		WifiCountry:         opts.WifiCountry,
		TelemetryURL:        telemetryURL,
		GuestSSID:           opts.WifiSSID,
		ROSAPIUser:          rosUser,
		ROSAPIPass:          rosPass,
	}
	// RB-08 deliver-once: the named admin password rides only the first-issue
	// script; later re-exports know the user exists but never re-print it.
	if includeSecrets {
		params.AdminPass = adminPass
	}
	applyTierARadius(&params)
	if err := ValidateBootstrapParams(params); err != nil {
		return BootstrapResult{}, err
	}

	rsc := RenderRSC(params)

	wgOnce := WGOnce{
		PublicKey:           pubB64,
		Endpoint:            wgEndpoint,
		AllowedIP:           allowedIP,
		PersistentKeepalive: 25,
	}
	radOnce := RadiusOnce{
		Server:        params.RadiusHost,
		AuthPort:      authPort,
		AcctPort:      acctPort,
		NasIdentifier: r.NasIdentifier,
		SecretOnce:    radiusSecret, // org secret always returned for operator convenience
	}
	if includeSecrets {
		wgOnce.PrivateKeyOnce = privB64
	}

	warnings := []string{
		"Treat the .rsc file as a password. Store offline.",
		"Winbox/SSH/API are allowed from the WireGuard mgmt subnet and local 192.168.88.0/24 (lockout-safe OOB).",
		"After import: customer WiFi SSID is Syntropy WiFi (open). For Winbox, use Ethernet or 192.168.88.1 if the tunnel is not up yet.",
		fmt.Sprintf("Script assumes %s is WAN; change WAN interface in Details if your uplink differs.", wan),
		"Phase A leaves the hotspot bridge without ports until Phase B (or complete site kit). Hotspot needs LAN/WLAN members.",
		"Verify WireGuard last-handshake under Admin → Sites (refreshes every few seconds from the hub).",
		fmt.Sprintf("RADIUS Auth/Acct → %s:%d/%d (UDP). CoA still arrives only on WireGuard.", params.RadiusHost, authPort, acctPort),
		"Router private key ≠ hub private key (correct). Router peers the hub public key; hub peers the router public key.",
	}
	if hubPeerErr != nil {
		warnings = append(warnings, "CRITICAL: hub peer registration failed — router will stay Offline until this is fixed: "+hubPeerErr.Error())
	}
	if hubPub == "" || hubPub == "LAB_HUB_PUBLIC_KEY" || hubPub == "HUB_PUBLIC_KEY_CONFIGURE_ME" {
		warnings = append(warnings, "CRITICAL: SYNTROPY_WG_HUB_PUBLIC_KEY is unset or a lab placeholder — WireGuard handshake will fail until a real hub public key is configured.")
	}
	if radiusHost == "" || strings.EqualFold(radiusHost, "radius") {
		warnings = append(warnings, "CRITICAL: SYNTROPY_RADIUS_HOST is missing or invalid — set a resolvable FQDN or IP.")
	}
	// ROS 7.24 rejects hostnames in /radius add (device-verified 2026-10-04).
	// Tier A already replaced that host with the hub tunnel address.
	if !params.RadiusOverWG && radiusHost != "" && radiusHostResolved != radiusHost {
		warnings = append(warnings, fmt.Sprintf("RADIUS host %s was resolved to %s for the router script (RouterOS needs an IP in /radius add). Keep %s pointing at that address, or export with an IP directly.", radiusHost, radiusHostResolved, radiusHost))
	}
	if !params.RadiusOverWG && radiusHost != "" && radiusHostResolved == radiusHost && net.ParseIP(radiusHost) == nil {
		warnings = append(warnings, "CRITICAL: RADIUS host '"+radiusHost+"' could not be resolved to an IP — the router will REJECT the RADIUS client line (RouterOS 7.24 accepts only IPs there) and AAA will not come up. Set SYNTROPY_RADIUS_HOST to a router-reachable IP and regenerate.")
	}
	if portalHost == "" || portalHost == "localhost" {
		warnings = append(warnings, "Portal base is localhost or empty — set SYNTROPY_PUBLIC_PORTAL_BASE to a public FQDN so the walled garden can open Gate for unauthenticated clients.")
	}
	if params.RadiusOverWG {
		warnings = append(warnings, "RadiusOverWG=true: RADIUS client src-address is the tunnel IP. FreeRADIUS must accept and route via WireGuard.")
	}
	if includeSecrets {
		warnings = append(warnings, "WireGuard private key is embedded in this .rsc. Store offline. After Online, re-export omits the private key unless you Rotate.")
	} else {
		warnings = append(warnings, "WireGuard private key omitted (router already online). Use Rotate keys to regenerate a new keypair.")
	}
	// RB-08 honesty: what the operator got, and what happens to `admin`.
	if adminErr != nil || adminUser == "" {
		warnings = append(warnings, "Router admin credential unavailable (KMS failure?) — the factory admin account remains the only management login; fix KMS and re-run Rotate.")
	} else if includeSecrets {
		warnings = append(warnings, "Named router admin '"+adminUser+"' is embedded in this .rsc (delivered once). The auto-hardening push disables the factory admin after the tunnel is Online.")
	} else {
		warnings = append(warnings, "Named router admin '"+adminUser+"' already exists; its password was delivered on first bootstrap only.")
	}

	checklist := []string{
		"Paste or zero-touch import the full script on the router",
		"Confirm ether1 gets a WAN address (or change WAN interface)",
		"Attach LAN/WLAN to bridge-syntropy-hs if needed",
		"Confirm WireGuard peer handshake (online) in Syntropy admin",
		"Client on hotspot should receive 10.10.0.x via DHCP and hit Gate /p/" + r.PortalSlug,
	}
	if opts.Mode == BootstrapModeVPNOnly {
		checklist = []string{
			"Paste VPN-only script in RouterOS terminal",
			"Confirm WireGuard handshake in admin",
			"Re-run Full profile for RADIUS, hotspot DHCP/NAT, and walled garden",
		}
	}

	ports := []string{
		"OUT UDP " + portOnly(s.wgEndpoint, "51820") + " → WireGuard hub",
		"OUT UDP 1812/1813 → RADIUS auth/acct",
		"IN  UDP 3799 on WG → RADIUS CoA/DM",
		"IN  TCP 22/8291/8728 only on WG (SSH/Winbox/API)",
		"IN  TCP 80/443 on hotspot interfaces (captive portal)",
	}

	// Persist artifact + zero-touch URL (path token)
	zt, artifactID, err := s.storeBootstrapArtifact(ctx, orgID, routerID, actor, opts.Mode, rsc, wan)
	if err != nil {
		// Non-fatal for lab if migration missing — still return script body
		warnings = append(warnings, "Zero-touch link unavailable: "+err.Error())
		return BootstrapResult{
			RouterID:            r.ID,
			NasIdentifier:       r.NasIdentifier,
			PortalSlug:          r.PortalSlug,
			Mode:                opts.Mode,
			RSC:                 rsc,
			WireGuard:           wgOnce,
			Radius:              radOnce,
			HotspotLoginBaseURL: r.HotspotLoginBaseURL,
			SecretsDelivered:    includeSecrets,
			AdminUser:           adminUser,
			Sections:            ScriptSections(opts.Mode),
			Checklist:           checklist,
			Warnings:            warnings,
		}, nil
	}

	checklist = append([]string{
		"ZERO-TOUCH: paste the command into RouterOS New Terminal (it brings up WAN DHCP + DNS, then imports)",
	}, checklist...)

	warnings = append(warnings,
		"Zero-touch download link expires and is rate-limited. Treat the URL like a password.",
		"Router must resolve DNS and reach "+trimSlash(s.apiBase)+" over HTTPS (or HTTP in lab).",
	)

	return BootstrapResult{
		RouterID:            r.ID,
		NasIdentifier:       r.NasIdentifier,
		PortalSlug:          r.PortalSlug,
		Mode:                opts.Mode,
		RSC:                 rsc,
		WireGuard:           wgOnce,
		Radius:              radOnce,
		HotspotLoginBaseURL: r.HotspotLoginBaseURL,
		SecretsDelivered:    includeSecrets,
		AdminUser:           adminUser,
		Sections:            ScriptSections(opts.Mode),
		Ports:               ports,
		Checklist:           checklist,
		Warnings:            warnings,
		PortMap:             portMapFor(opts.Mode, wan, mgmtPort, bridgePorts),
		ZeroTouch:           zt,
		ArtifactID:          &artifactID,
		DownloadURL:         zt.URL,
		ExpiresAt:           &zt.ExpiresAt,
		MaxDownloads:        10,
	}, nil
}

func trimSlash(u string) string {
	return strings.TrimRight(u, "/")
}

// bootstrapSeed renders and stores the enrollment seed artifact (EN-15).
// No key material, no peer state, no credential issuance happens here: the
// device enrolls with its own keypair and EnrollEdge performs the same
// IP-stable peer/NAS/credential work the keyed bootstrap does.
func (s *Service) bootstrapSeed(ctx context.Context, orgID, routerID, actor uuid.UUID, opts BootstrapOptions) (BootstrapResult, error) {
	r, err := s.GetRouter(ctx, orgID, routerID)
	if err != nil {
		return BootstrapResult{}, err
	}
	issue, err := s.IssueEnrollToken(ctx, orgID, routerID)
	if err != nil {
		return BootstrapResult{}, err
	}
	enrollURL := strings.TrimRight(s.apiBase, "/") + "/v1/edge/enroll"
	wan := opts.WANInterface
	if wan == "" {
		wan = r.WANInterface
	}
	if wan == "" {
		wan = "ether1"
	}
	hsDNS := opts.HotspotDNSName
	if hsDNS == "" && r.HotspotDNSName != nil {
		hsDNS = *r.HotspotDNSName
	}
	if strings.TrimSpace(hsDNS) == "" {
		hsDNS = DefaultHotspotDNSName
	}
	bridgePorts := opts.BridgePorts
	if !opts.CompleteSiteKit {
		bridgePorts = nil
	}
	mgmtPort := strings.TrimSpace(opts.MgmtPort)
	if mgmtPort == "" {
		taken := map[string]bool{wan: true}
		for _, p := range bridgePorts {
			taken[strings.TrimSpace(p)] = true
		}
		for i := 2; i <= 32; i++ {
			cand := fmt.Sprintf("ether%d", i)
			if !taken[cand] {
				mgmtPort = cand
				break
			}
		}
	}
	portalHost := hostFromURL(s.portalHost)
	apiHost := hostFromURL(s.apiBase)
	apUplinks, err := s.listAccessPointUplinks(ctx, orgID, routerID)
	if err != nil {
		return BootstrapResult{}, err
	}
	params := BootstrapParams{
		NasIdentifier:  r.NasIdentifier,
		PortalSlug:     r.PortalSlug,
		RouterID:       r.ID.String(),
		Mode:           BootstrapModeSeed,
		WGEndpoint:     s.wgEndpoint,
		PortalHost:     portalHost,
		APIHost:        apiHost,
		InsecureFetch:  s.fetchInsecure,
		EdgeCACertURL:  s.edgeCACertURL(),
		AntiSharing:    AntiSharingEnabled(r.DesiredNetworkConfig),
		WANInterface:   wan,
		HSGatewayCIDR:  opts.HSGatewayCIDR,
		HSPoolRanges:   opts.HSPoolRanges,
		HotspotDNSName: hsDNS,
		BridgePorts:    bridgePorts,
		APUplinks:      apUplinks,
		MgmtPort:       mgmtPort,
		WifiEnabled:    opts.WifiEnabled,
		WifiSSID:       opts.WifiSSID,
		WifiIface:      opts.WifiIface,
		WifiCountry:    opts.WifiCountry,
		GuestSSID:      opts.WifiSSID,
	}
	if err := ValidateBootstrapParams(params); err != nil {
		return BootstrapResult{}, err
	}
	pathRaw, pathHash, err := mintBootstrapToken()
	if err != nil {
		return BootstrapResult{}, err
	}
	confirmRaw, confirmHash, err := mintBootstrapToken()
	if err != nil {
		return BootstrapResult{}, err
	}
	confirmURL := strings.TrimRight(s.apiBase, "/") + "/v1/bootstrap/" + confirmRaw + "/confirm"
	rsc := RenderStage1RSC(Stage1Params{
		BootstrapParams: params,
		Issue:           issue,
		EnrollURL:       enrollURL,
		ConfirmURL:      confirmURL,
	})

	// Provisioning stage: the seed artifact is issued (device has not
	// enrolled yet).
	if _, err := s.pool.Exec(ctx, `
		UPDATE routers SET setup_state = $2, wan_interface = $3,
			hotspot_dns_name = COALESCE(NULLIF($4, ''), hotspot_dns_name),
			provision_stage = 'seeding', provision_status = $5,
			stage2_cursor = 0, stage2_spec = $6::jsonb,
			stage_detail = 'waiting for paste', stage_updated_at = NOW(), updated_at = NOW()
		WHERE id = $1
	`, routerID, string(SetupBootstrapIssued), wan, hsDNS, ProvisionStatusPendingPaste, stagedSpecJSON(opts, r, wan, hsDNS, s.portalHost, bridgePorts)); err != nil {
		return BootstrapResult{}, err
	}
	_, _ = s.pool.Exec(ctx, `
		INSERT INTO audit_logs (org_id, actor_user_id, actor_type, action, entity_type, entity_id, metadata)
		VALUES ($1,$2,'user','router.bootstrap','router',$3,$4::jsonb)
	`, orgID, actor, routerID, fmt.Sprintf(`{"mode":"seed","flow":"staged"}`))

	zt, artifactID, err := s.storeStagedBootstrapArtifact(ctx, orgID, routerID, actor, rsc, pathRaw, pathHash, confirmHash)
	if err != nil {
		return BootstrapResult{
			RouterID: r.ID, NasIdentifier: r.NasIdentifier, PortalSlug: r.PortalSlug,
			Mode: BootstrapModeSeed, RSC: rsc, Sections: ScriptSections(BootstrapModeSeed),
			Checklist: seedChecklist(r.PortalSlug), Warnings: []string{
				"Zero-touch link unavailable: " + err.Error(),
				fmt.Sprintf("Enrollment token expires %s — regenerate the paste if the install slips.", issue.ExpiresAt.UTC().Format(time.RFC3339)),
			},
			Enrollment: &issue,
		}, nil
	}
	ttl := s.enrollTTL
	if ttl <= 0 {
		ttl = defaultEnrollTTL
	}
	return BootstrapResult{
		RouterID:      r.ID,
		NasIdentifier: r.NasIdentifier,
		PortalSlug:    r.PortalSlug,
		Mode:          BootstrapModeSeed,
		RSC:           rsc,
		Sections:      ScriptSections(BootstrapModeSeed),
		Checklist:     seedChecklist(r.PortalSlug),
		Warnings: []string{
			"Paste the one-line command. The import runs in the background — leave the terminal open until Admin shows Connected.",
			fmt.Sprintf("The download link is single-use and expires in 30 minutes. The enrollment token inside the script expires %s (%s).", issue.ExpiresAt.UTC().Format(time.RFC3339), ttl),
			"The Connect script does not change the factory LAN address, factory LAN ports, the admin user, or MAC-Winbox.",
			"The router generates its own WireGuard keypair — the private key never leaves the device.",
			"Guest Wi-Fi, RADIUS, firewall hardening, and admin disable arrive over the tunnel after the handshake, when you apply Configuration.",
		},
		Enrollment:   &issue,
		PortMap:      portMapFor(BootstrapModeSeed, wan, "", bridgePorts),
		ZeroTouch:    zt,
		ArtifactID:   &artifactID,
		DownloadURL:  zt.URL,
		ExpiresAt:    &zt.ExpiresAt,
		MaxDownloads: 1,
	}, nil
}

func seedChecklist(portalSlug string) []string {
	return []string{
		"Paste the one-line fetch + :execute command into New Terminal (the router needs internet; factory WAN DHCP on ether1 is usually enough)",
		"The import runs in the background — watch SYNTROPY: lines in the log",
		"Wait until Admin shows Connected, then Configuring, then Ready. Configuration is applied over the tunnel; do not paste another script",
		"After Ready, a client on the guest network should receive 10.10.0.x and hit Gate /p/" + portalSlug,
	}
}

func stagedSpecJSON(opts BootstrapOptions, r Router, wan, hsDNS, portalHost string, bridgePorts []string) []byte {
	b, _ := json.Marshal(Stage2Spec{
		WANInterface:    wan,
		HotspotDNSName:  hsDNS,
		HSGatewayCIDR:   opts.HSGatewayCIDR,
		HSPoolRanges:    opts.HSPoolRanges,
		BridgePorts:     bridgePorts,
		CompleteSiteKit: opts.CompleteSiteKit,
		WifiEnabled:     opts.WifiEnabled,
		WifiSSID:        opts.WifiSSID,
		WifiIface:       opts.WifiIface,
		WifiCountry:     opts.WifiCountry,
		NasIdentifier:   r.NasIdentifier,
		PortalSlug:      r.PortalSlug,
		PortalHost:      portalHost,
	})
	return b
}

func (s *Service) storeBootstrapArtifact(
	ctx context.Context,
	orgID, routerID, actor uuid.UUID,
	mode BootstrapMode,
	rsc string,
	wan string,
) (*ZeroTouchBundle, uuid.UUID, error) {
	tokenBytes := make([]byte, 24)
	if _, err := rand.Read(tokenBytes); err != nil {
		return nil, uuid.Nil, err
	}
	pathToken := base64.RawURLEncoding.EncodeToString(tokenBytes)
	expires := time.Now().UTC().Add(72 * time.Hour)
	base := trimSlash(s.apiBase)
	downloadURL := fmt.Sprintf("%s/v1/bootstrap/%s/rsc", base, pathToken)

	https := strings.HasPrefix(downloadURL, "https://")
	zeroTouch := FetchImportCommand(downloadURL, "syntropy-bootstrap.rsc", wan, https)
	fetchOnly := FetchOnlyCommand(downloadURL, "syntropy-bootstrap.rsc", wan, https)

	// Revoke prior active tokens for this router on new generate/rotate
	_, _ = s.pool.Exec(ctx, `
		UPDATE router_bootstrap_artifacts SET revoked_at = NOW()
		WHERE router_id = $1 AND revoked_at IS NULL
	`, routerID)

	var (
		id        uuid.UUID
		ct, dek   []byte
		keyID     string
		keyVer    int
		rscStored = rsc
	)
	// RB-12 (F8): the render carries the org RADIUS secret, the ROS API
	// password and the MAC-auth password on every export — KMS-envelope it and
	// blank the plaintext column when a provider is configured. Plaintext
	// remains only in the lab (no KMS).
	if s.kms != nil {
		if e, err := s.kms.Encrypt([]byte(rsc), kms.AAD(orgID, kms.PurposeBootstrapArtifact)); err == nil {
			ct, dek, keyID, keyVer = e.Ciphertext, e.DEKWrapped, e.KeyID, e.KeyVersion
			rscStored = ""
		}
	}
	// EN-12/EN-03: artifact kind ('bootstrap'|'seed') and a per-router
	// monotonic generation so superseded files are identifiable in the UI.
	var generation int
	if err := s.pool.QueryRow(ctx,
		`SELECT COALESCE(MAX(generation),0)+1 FROM router_bootstrap_artifacts WHERE router_id = $1`,
		routerID).Scan(&generation); err != nil {
		generation = 1
	}
	kind := "bootstrap"
	if mode == BootstrapModeSeed {
		kind = "seed"
	}
	err := s.pool.QueryRow(ctx, `
		INSERT INTO router_bootstrap_artifacts (
			org_id, router_id, path_token, mode, rsc_body,
			rsc_body_ciphertext, rsc_body_dek_wrapped, rsc_body_kms_key_id, rsc_body_key_version,
			zero_touch_cmd, download_url, expires_at, max_downloads, created_by_user_id,
			kind, generation
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,10,$13,$14,$15)
		RETURNING id
	`, orgID, routerID, pathToken, string(mode), rscStored,
		ct, dek, keyID, keyVer,
		zeroTouch, downloadURL, expires, actor, kind, generation).Scan(&id)
	if err != nil {
		return nil, uuid.Nil, err
	}

	return &ZeroTouchBundle{
		Command:   zeroTouch,
		FetchOnly: fetchOnly,
		URL:       downloadURL,
		ExpiresAt: expires,
	}, id, nil
}

// BootstrapArtifactRow is one onboarding artifact as surfaced in the admin
// UI (EN-18): kind, generation, delivery status. The script body is never
// returned here — bodies only ever leave via the expiring download route.
type BootstrapArtifactRow struct {
	ID               uuid.UUID  `json:"id"`
	Kind             string     `json:"kind"`
	Mode             string     `json:"mode"`
	Generation       int        `json:"generation"`
	CreatedAt        time.Time  `json:"created_at"`
	ExpiresAt        time.Time  `json:"expires_at"`
	DownloadCount    int        `json:"download_count"`
	MaxDownloads     int        `json:"max_downloads"`
	LastDownloadedAt *time.Time `json:"last_downloaded_at,omitempty"`
	RevokedAt        *time.Time `json:"revoked_at,omitempty"`
	Superseded       bool       `json:"superseded"`
}

// ListBootstrapArtifacts returns the onboarding artifacts for a router,
// newest generation first (EN-18). Only the newest artifact is ever
// importable; everything older is flagged superseded for the UI banner.
func (s *Service) ListBootstrapArtifacts(ctx context.Context, orgID, routerID uuid.UUID) ([]BootstrapArtifactRow, error) {
	// 404 for another org's router, same as every other /routers/{id} route.
	if _, err := s.GetRouter(ctx, orgID, routerID); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, kind, mode, generation, created_at, expires_at,
		       download_count, max_downloads, last_downloaded_at, revoked_at
		FROM router_bootstrap_artifacts
		WHERE org_id = $1 AND router_id = $2
		ORDER BY generation DESC, created_at DESC
		LIMIT 50
	`, orgID, routerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BootstrapArtifactRow
	var maxGen int
	for rows.Next() {
		var a BootstrapArtifactRow
		if err := rows.Scan(&a.ID, &a.Kind, &a.Mode, &a.Generation, &a.CreatedAt, &a.ExpiresAt,
			&a.DownloadCount, &a.MaxDownloads, &a.LastDownloadedAt, &a.RevokedAt); err != nil {
			return nil, err
		}
		if a.Generation > maxGen {
			maxGen = a.Generation
		}
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Superseded = out[i].Generation < maxGen || out[i].RevokedAt != nil
	}
	return out, nil
}

// FetchBootstrapRSC serves the stored script for a path token (public, rate-limited by max_downloads).
func (s *Service) FetchBootstrapRSC(ctx context.Context, pathToken string) (body string, filename string, err error) {
	var (
		id      uuid.UUID
		orgID   uuid.UUID
		rsc     string
		ct, dek []byte
		keyID   *string
		keyVer  *int
		expires time.Time
		maxDL   int
		count   int
		revoked *time.Time
		portal  string
	)
	id, orgID, _, rsc, ct, dek, keyID, keyVer, expires, maxDL, count, revoked, portal, err = s.lookupBootstrapArtifact(ctx, pathToken)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", ErrNotFound
	}
	if err != nil {
		return "", "", err
	}
	ctx = auth.WithResolvedOrg(ctx, orgID)
	if revoked != nil {
		return "", "", ErrNotFound
	}
	if time.Now().UTC().After(expires) {
		return "", "", ErrNotFound
	}
	if count >= maxDL {
		return "", "", ErrConflict
	}
	// RB-12: sealed rows decrypt with the artifact purpose; legacy rows written
	// before migration 000038 lazily backfill to sealed storage on first read.
	switch {
	case len(ct) > 0 && s.kms != nil:
		pt, derr := s.kms.Decrypt(kms.Envelope{
			Ciphertext: ct, DEKWrapped: dek, KeyID: derefStr(keyID), KeyVersion: derefInt(keyVer),
		}, kms.AAD(orgID, kms.PurposeBootstrapArtifact))
		if derr != nil {
			return "", "", derr
		}
		rsc = string(pt)
	case rsc != "" && s.kms != nil:
		if e, serr := s.kms.Encrypt([]byte(rsc), kms.AAD(orgID, kms.PurposeBootstrapArtifact)); serr == nil {
			_, _ = s.pool.Exec(ctx, `
				UPDATE router_bootstrap_artifacts SET
					rsc_body = '',
					rsc_body_ciphertext = $2, rsc_body_dek_wrapped = $3,
					rsc_body_kms_key_id = $4, rsc_body_key_version = $5
				WHERE id = $1
			`, id, e.Ciphertext, e.DEKWrapped, e.KeyID, e.KeyVersion)
		}
	}
	tag, uerr := s.pool.Exec(ctx, `
		UPDATE router_bootstrap_artifacts
		SET download_count = download_count + 1, last_downloaded_at = NOW()
		WHERE id = $1 AND download_count < max_downloads
	`, id)
	if uerr != nil {
		return "", "", uerr
	}
	if tag.RowsAffected() != 1 {
		return "", "", ErrConflict
	}
	name := "syntropy-bootstrap.rsc"
	if portal != "" {
		name = "syntropy-" + portal + "-bootstrap.rsc"
	}
	return rsc, name, nil
}

// ResolveRouterBySlug for portal.
func (s *Service) ResolveRouterBySlug(ctx context.Context, slug string) (Router, string, error) {
	var r Router
	var siteName, orgStatus string
	// p_sole counts every non-disabled router, including a suspended org, so a
	// mixed fleet does not collapse onto the one active router. p_active_org_only
	// stays false; a non-active org_status is not found and is not queried again.
	err := s.pool.QueryRow(ctx, `
		SELECT id, org_id, site_id, name, portal_slug, nas_identifier, enforcement_mode,
		       hotspot_login_base_url, hotspot_dns_name, wg_public_key, wg_allowed_ip, status, last_handshake_at,
		       created_at, updated_at, site_name, org_status
		FROM syntropy_resolve_router_slug($1, true, false)
	`, slug).Scan(
		&r.ID, &r.OrgID, &r.SiteID, &r.Name, &r.PortalSlug, &r.NasIdentifier, &r.EnforcementMode,
		&r.HotspotLoginBaseURL, &r.HotspotDNSName, &r.WGPublicKey, &r.WGAllowedIP, &r.Status, &r.LastHandshakeAt,
		&r.CreatedAt, &r.UpdatedAt, &siteName, &orgStatus,
	)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && orgStatus != "active") {
		return Router{}, "", ErrNotFound
	}
	if err != nil {
		return Router{}, "", err
	}
	return r, siteName, nil
}

// requireOrgActive maps a non-active org to ErrForbidden for operator paths.
// Portal resolve maps the same helper to not-found so the guest response stays generic.
func (s *Service) requireOrgActive(ctx context.Context, orgID uuid.UUID) error {
	err := orgs.NewService(s.pool, nil).RequireActive(ctx, orgID)
	if err == nil {
		return nil
	}
	if errors.Is(err, orgs.ErrNotActive) || errors.Is(err, orgs.ErrNotFound) {
		return ErrForbidden
	}
	return err
}

func hostFromURL(u string) string {
	u = strings.TrimPrefix(u, "https://")
	u = strings.TrimPrefix(u, "http://")
	if i := strings.Index(u, "/"); i >= 0 {
		u = u[:i]
	}
	return u
}

// Ensure IP parse for allowed
var _ = net.ParseIP

const platformNASName = "0.0.0.0/0"
const platformNASShort = "syntropy-cgnat"

// tierANASShortRe is the NAS-Identifier class syntropy_coa_secret will return.
var tierANASShortRe = regexp.MustCompile(`^syn-[0-9a-f]{11}$`)

func (s *Service) upsertPlatformNAS(ctx context.Context, tx pgx.Tx, secret string) error {
	secret = strings.TrimSpace(secret)
	if secret == "" {
		return fmt.Errorf("%w: radius secret empty", ErrInvalidInput)
	}
	// A second company's enroll must not replace the secret the public path still uses.
	if secret != strings.TrimSpace(s.radiusSecret) {
		return fmt.Errorf("%w: catch-all secret must be the platform RADIUS secret", ErrInvalidInput)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM nas WHERE nasname = $1 OR shortname = $2`, platformNASName, platformNASShort); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO nas (nasname, shortname, type, secret, description)
		VALUES ($1, $2, 'other', $3, 'platform CGNAT catch-all (NAS-Identifier isolates tenants)')
	`, platformNASName, platformNASShort, secret)
	return err
}

// writePlatformCatchAll updates 0.0.0.0/0 only when the platform secret is configured.
// An empty platform secret leaves the row alone so an org secret cannot replace it.
func (s *Service) writePlatformCatchAll(ctx context.Context, tx pgx.Tx) error {
	if strings.TrimSpace(s.radiusSecret) == "" {
		return nil
	}
	return s.upsertPlatformNAS(ctx, tx, s.radiusSecret)
}

// nasHost is host(wg_allowed_ip): the address without a mask. Postgres host()
// of an IPv4 inet is this string. The catch-all is never a tier-A nasname.
func nasHost(allowed string) (string, error) {
	allowed = strings.TrimSpace(allowed)
	if allowed == "" || allowed == platformNASName {
		return "", fmt.Errorf("%w: tier A nasname must be a host address", ErrInvalidInput)
	}
	ipPart := allowed
	if slash := strings.IndexByte(allowed, '/'); slash >= 0 {
		ipPart = allowed[:slash]
	}
	ip := net.ParseIP(ipPart)
	if ip == nil || ip.To4() == nil {
		return "", fmt.Errorf("%w: tier A nasname must be an IPv4 host", ErrInvalidInput)
	}
	host := ip.To4().String()
	if host == "0.0.0.0" {
		return "", fmt.Errorf("%w: tier A nasname must be a host address", ErrInvalidInput)
	}
	return host, nil
}

// upsertTierANAS inserts the tunnel client row for one router.
// It does not delete nasname 0.0.0.0/0 and does not change that row's secret.
func (s *Service) upsertTierANAS(ctx context.Context, tx pgx.Tx, orgID, routerID uuid.UUID, wgAllowedIP, nasIdentifier, orgSecret string) error {
	short := strings.TrimSpace(nasIdentifier)
	secret := strings.TrimSpace(orgSecret)
	if !tierANASShortRe.MatchString(short) {
		return fmt.Errorf("%w: tier A shortname must be syn- plus 11 hex", ErrInvalidInput)
	}
	if secret == "" || orgID == uuid.Nil || routerID == uuid.Nil {
		return fmt.Errorf("%w: tier A NAS incomplete", ErrInvalidInput)
	}
	host, err := nasHost(wgAllowedIP)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		DELETE FROM nas
		 WHERE nasname IS DISTINCT FROM '0.0.0.0/0'
		   AND shortname IS DISTINCT FROM 'syntropy-cgnat'
		   AND (shortname = $1 OR nasname = $2 OR router_id = $3)
	`, short, host, routerID); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO nas (nasname, shortname, type, secret, description, org_id, router_id)
		VALUES ($1, $2, 'other', $3, 'tier A tunnel client', $4, $5)
	`, host, short, secret, orgID, routerID)
	return err
}

// EnsurePlatformNAS writes the CGNAT catch-all into SQL nas so a FreeRADIUS
// restart with read_clients=yes is not empty. The live packet path is
// clients.conf ipaddr=0.0.0.0/0; this keeps SQL in sync for ops/outbox.
func (s *Service) EnsurePlatformNAS(ctx context.Context) error {
	if s == nil || strings.TrimSpace(s.radiusSecret) == "" {
		return nil
	}
	if s.pool == nil {
		return nil
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := s.upsertPlatformNAS(ctx, tx, s.radiusSecret); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// allocatePeerIPTx takes the next unused host from the hub /24 (global, not per-org).
func (s *Service) allocatePeerIPTx(ctx context.Context, tx pgx.Tx, base string) (string, error) {
	if base == "" {
		base = s.wgSubnetBase
	}
	_, _ = tx.Exec(ctx, `
		INSERT INTO hub_ip_allocator (id, next_octet) VALUES (1, 2)
		ON CONFLICT (id) DO NOTHING
	`)
	for i := 0; i < 253; i++ {
		var octet int
		err := tx.QueryRow(ctx, `
			UPDATE hub_ip_allocator
			SET next_octet = CASE WHEN next_octet >= 254 THEN 2 ELSE next_octet + 1 END
			WHERE id = 1
			RETURNING CASE WHEN next_octet = 2 THEN 254 ELSE next_octet - 1 END
		`).Scan(&octet)
		if err != nil {
			return "", fmt.Errorf("hub ip allocator: %w", err)
		}
		if !ValidPeerOctet(octet) {
			continue
		}
		ip := FormatPeerIP(base, octet)
		host := strings.TrimSuffix(ip, "/32")
		var taken bool
		// Global across orgs: RLS would hide other tenants' peers here.
		if err := tx.QueryRow(ctx, `SELECT syntropy_wg_ip_taken($1)`, host).Scan(&taken); err != nil {
			return "", err
		}
		if !taken {
			return ip, nil
		}
	}
	return "", fmt.Errorf("%w: WG peer IP pool exhausted", ErrInvalidInput)
}

// subnetBase24 turns "10.66.0.0/24" into "10.66.0" for peer .N assignment.
func subnetBase24(cidr string) string {
	cidr = strings.TrimSpace(cidr)
	ipPart := strings.Split(cidr, "/")[0]
	parts := strings.Split(ipPart, ".")
	if len(parts) == 4 {
		return parts[0] + "." + parts[1] + "." + parts[2]
	}
	return "10.66.0"
}

// deleteRouterNASSQL removes the router's tier-A RADIUS client. nas.router_id
// has no FK, so without this a deleted router left a live client (and its org
// secret) for its old tunnel IP. The CGNAT catch-all is never touched.
const deleteRouterNASSQL = `
		DELETE FROM nas
		 WHERE router_id = $1 AND org_id = $2
		   AND nasname IS DISTINCT FROM '0.0.0.0/0'
		   AND shortname IS DISTINCT FROM 'syntropy-cgnat'`

// cleanupDeletedRouter drops state that outlives the routers row: the SQL
// NAS client and the hub WireGuard peer. Best-effort; failures are logged.
func (s *Service) cleanupDeletedRouter(ctx context.Context, orgID, routerID uuid.UUID) {
	if _, err := s.pool.Exec(ctx, deleteRouterNASSQL, routerID, orgID); err != nil {
		slog.Warn("router delete: nas cleanup", "router_id", routerID, "error", err, "component", "fleet")
	}
	hub := s.hub
	if hub == nil || !hub.Enabled() {
		return
	}
	go func(rid string) {
		pctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		peers, err := hub.ListStorePeers(pctx)
		if err != nil {
			slog.Warn("router delete: hub peer list", "error", err, "component", "fleet")
			return
		}
		for _, peer := range peers {
			if peer.RouterID != rid {
				continue
			}
			if err := hub.RemovePeer(pctx, peer.PublicKey); err != nil {
				slog.Warn("router delete: hub peer remove", "error", err, "component", "fleet")
			}
		}
	}(routerID.String())
}
