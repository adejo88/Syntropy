package fleet

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/salanium/syntropy/services/api/internal/auditlog"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/kms"
	"github.com/salanium/syntropy/services/api/internal/orgs"
	"github.com/salanium/syntropy/services/api/internal/platformbilling"
	"github.com/salanium/syntropy/services/api/internal/ratelimit"
)

// Enrollment onboarding (EN-13/14): a seed script carries a single-use,
// short-TTL enrollment token; the router generates its own WireGuard keypair
// and exchanges token+public key for per-router credentials at
// POST /v1/edge/enroll. The raw token is stored hashed (sha256) — the token
// is a bootstrap capability, not a long-lived secret.

const (
	// defaultEnrollTTL balances install-time latency against token leakage
	// window. Generous because the router's NTP may not have synced at seed
	// time (EN-13); skew tolerance is handled by the DB comparison being >=.
	defaultEnrollTTL = 15 * time.Minute
	// enrollMaxBody bounds the JSON request the router POSTs.
	enrollMaxBody = 4 * 1024
)

// ErrEnrollRejected is the ONLY error surfaced to the device — every internal
// failure (bad token, expired, router mismatch, bad key) collapses to it so
// the endpoint cannot be used to probe state (EN-19). The specific reason is
// logged and audited server-side. The handler returns it as HTTP 200 +
// error=ENROLL_REJECTED so RouterOS fetch does not discard the body.
var ErrEnrollRejected = errors.New("enrollment rejected")

// EnrollRejection carries the machine-readable reason so the handler can
// include it in the response body.
type EnrollRejection struct {
	Err    error
	Reason string
}

func (e EnrollRejection) Error() string { return e.Reason }
func (e EnrollRejection) Unwrap() error { return e.Err }

// EnrollRequest is the JSON body the seed script POSTs.
type EnrollRequest struct {
	Token  string `json:"token"`
	UUID   string `json:"uuid"` // NAS-Identifier of the router the token was issued for
	PubKey string `json:"pubkey"`
	Board  string `json:"board"`
	ROMS   string `json:"ros"`
	// Interfaces is a comma-separated "name" or "name:type" list collected
	// by stage 1 for the operator's stage-2 wizard. Wireless is "yes"/"no".
	Interfaces string `json:"interfaces"`
	Wireless   string `json:"wireless"`
}

// EnrollIssue is what token issuance returns to the operator/UI: the raw
// token (embedded in the seed script) and its expiry.
type EnrollIssue struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
}

// enrollTTLFromEnv reads SYNTROPY_ENROLL_TTL (Go duration); invalid/empty
// keeps the 15-minute default.
func enrollTTLFromEnv() time.Duration {
	if v := strings.TrimSpace(os.Getenv("SYNTROPY_ENROLL_TTL")); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d >= time.Minute && d <= 24*time.Hour {
			return d
		}
	}
	return defaultEnrollTTL
}

// hashEnrollToken is the at-rest form of a token (hex sha256). Lookup by hash
// is the constant-time story: the presented token never reaches a comparison.
func hashEnrollToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// mintEnrollToken returns 24 random bytes as unpadded base64url plus the hash
// stored server-side.
func mintEnrollToken() (raw, hash string, err error) {
	var b [24]byte
	if _, err = rand.Read(b[:]); err != nil {
		return "", "", err
	}
	raw = base64.RawURLEncoding.EncodeToString(b[:])
	return raw, hashEnrollToken(raw), nil
}

// validateEnrollPubkey accepts exactly a WireGuard public key: standard
// base64, 32 bytes (the router generated its own keypair; the hub rejects
// anything else at the WG layer anyway).
func validateEnrollPubkey(s string) error {
	if !wgKeyRe.MatchString(s) {
		return fmt.Errorf("pubkey is not a base64 WireGuard key")
	}
	raw, err := base64.StdEncoding.DecodeString(s)
	if err != nil || len(raw) != 32 {
		return errors.New("pubkey must decode to 32 bytes")
	}
	return nil
}

// IssueEnrollToken mints a fresh enrollment token for the router, revoking
// every prior unconsumed token (single live token per router: the seed script
// that embeds it is always the latest artifact, which already revokes its
// predecessors).
func (s *Service) IssueEnrollToken(ctx context.Context, orgID, routerID uuid.UUID) (EnrollIssue, error) {
	if bootstrapFrozen(routerID) {
		return EnrollIssue{}, ErrBootstrapFrozen
	}
	if err := s.requireOrgActive(ctx, orgID); err != nil {
		return EnrollIssue{}, err
	}
	if err := s.gate(ctx, orgID, platformbilling.ActEnroll); err != nil {
		return EnrollIssue{}, err
	}
	var one bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM routers WHERE id = $1 AND org_id = $2)`,
		routerID, orgID).Scan(&one); err != nil {
		return EnrollIssue{}, err
	}
	if !one {
		return EnrollIssue{}, ErrNotFound
	}
	raw, hash, err := mintEnrollToken()
	if err != nil {
		return EnrollIssue{}, err
	}
	ttl := s.enrollTTL
	if ttl <= 0 {
		ttl = defaultEnrollTTL
	}
	expires := time.Now().Add(ttl)
	if _, err := s.pool.Exec(ctx, `
		UPDATE enrollment_tokens SET revoked_at = NOW()
		WHERE router_id = $1 AND consumed_at IS NULL AND revoked_at IS NULL
	`, routerID); err != nil {
		return EnrollIssue{}, err
	}
	if _, err := s.pool.Exec(ctx, `
		INSERT INTO enrollment_tokens (org_id, router_id, token_hash, expires_at) VALUES ($1, $2, $3, $4)
	`, orgID, routerID, hash, expires); err != nil {
		return EnrollIssue{}, err
	}
	slog.Info("enrollment token issued", "router_id", routerID, "component", "fleet")
	return EnrollIssue{Token: raw, ExpiresAt: expires}, nil
}

// enrollNetContext is the shared network truth an enrollment response carries:
// hub endpoint/key, RADIUS host/ports/secret, mgmt subnet. Preference order
// mirrors Bootstrap: org_network_profiles first, env overrides, live hub key.
type enrollNetContext struct {
	hubEndpointHost string
	hubEndpointPort int
	hubPubKey       string
	hubCoaIP        string
	mgmtSubnet      string
	subnetBase      string
	radiusHost      string // resolved to an IP (RouterOS rejects hostnames)
	radiusAuthPort  int
	radiusAcctPort  int
	orgSecret       string // script and tier-A nas secret; never the platform secret
	profileReady    bool
}

// hubEndpointPort is the port of SYNTROPY_WG_HUB_ENDPOINT, or 51820 when the
// endpoint has no usable port. A ready org network profile still overrides it.
func hubEndpointPort(endpoint string) int {
	port, err := strconv.Atoi(portOnly(strings.TrimSpace(endpoint), "51820"))
	if err != nil || port <= 0 || port > 65535 {
		return 51820
	}
	return port
}

func (s *Service) enrollNetContext(ctx context.Context, orgID uuid.UUID) (enrollNetContext, error) {
	nc := enrollNetContext{
		hubEndpointPort: 51820,
		radiusAuthPort:  1812,
		radiusAcctPort:  1813,
		subnetBase:      s.wgSubnetBase,
	}
	// Org RADIUS secret (same KMS path as Bootstrap).
	var ct, dek []byte
	var keyID string
	var keyVer int
	if err := s.pool.QueryRow(ctx, `
		SELECT radius_secret_ciphertext, radius_secret_dek_wrapped, radius_secret_kms_key_id, radius_secret_key_version
		FROM organizations WHERE id = $1
	`, orgID).Scan(&ct, &dek, &keyID, &keyVer); err != nil {
		return nc, err
	}
	if len(ct) == 0 {
		return nc, errors.New("org radius secret missing")
	}
	secretBytes, err := s.kms.Decrypt(kms.Envelope{Ciphertext: ct, DEKWrapped: dek, KeyID: keyID, KeyVersion: keyVer}, kms.AAD(orgID, kms.PurposeRadiusSecret))
	if err != nil {
		return nc, err
	}
	// ShouldUsePlatformRADIUS is not a tier. The script gets the org secret.
	nc.orgSecret = orgRADIUSSecret(secretBytes)

	var profHost, profWGKey, profRadius, profSubnet *string
	var profWGPort, profAuth, profAcct *int
	var profStatus string
	err = s.pool.QueryRow(ctx, `
		SELECT status, wg_endpoint_host, wg_endpoint_port, wg_hub_public_key,
		       radius_host, radius_auth_port, radius_acct_port, wg_subnet::text
		FROM org_network_profiles WHERE org_id = $1
	`, orgID).Scan(&profStatus, &profHost, &profWGPort, &profWGKey, &profRadius, &profAuth, &profAcct, &profSubnet)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nc, err
	}
	profReady := profStatus == "ready" && profHost != nil && *profHost != "" &&
		profWGKey != nil && *profWGKey != "" && profRadius != nil && *profRadius != ""

	nc.hubEndpointHost = hostOnly(s.wgEndpoint)
	nc.hubEndpointPort = hubEndpointPort(s.wgEndpoint)
	if profReady {
		if profHost != nil && *profHost != "" {
			port := 51820
			if profWGPort != nil && *profWGPort > 0 {
				port = *profWGPort
			}
			nc.hubEndpointHost = *profHost
			nc.hubEndpointPort = port
		}
		if profAuth != nil && *profAuth > 0 {
			nc.radiusAuthPort = *profAuth
		}
		if profAcct != nil && *profAcct > 0 {
			nc.radiusAcctPort = *profAcct
		}
		if profRadius != nil && *profRadius != "" {
			nc.radiusHost = *profRadius
		}
		if profSubnet != nil && subnetBase24(*profSubnet) != "" {
			nc.subnetBase = subnetBase24(*profSubnet)
		}
		if profWGKey != nil && usableHubPublicKey(*profWGKey) {
			nc.hubPubKey = strings.TrimSpace(*profWGKey)
		}
	}
	if h := strings.TrimSpace(s.wgHubPublicKey); usableHubPublicKey(h) {
		nc.hubPubKey = h // a real env key wins, same as Bootstrap
	}
	if nc.radiusHost == "" {
		nc.radiusHost = s.radiusHost
	}
	if !usableHubPublicKey(nc.hubPubKey) && s.hub != nil && s.hub.Enabled() {
		if key, err := s.hub.HubPublicKey(ctx); err == nil && usableHubPublicKey(key) {
			nc.hubPubKey = strings.TrimSpace(key)
		}
	}
	// RouterOS /radius add rejects hostnames (device-verified 2026-10-04):
	// resolve to an IPv4 like Bootstrap does, keep the hostname on failure
	// (the response consumer logs it and AAA won't come up — same honesty).
	nc.radiusHost = strings.TrimSpace(nc.radiusHost)
	if nc.radiusHost != "" && net.ParseIP(nc.radiusHost) == nil {
		if ips, err := net.LookupHost(nc.radiusHost); err == nil {
			for _, ip := range ips {
				if v4 := net.ParseIP(ip).To4(); v4 != nil {
					nc.radiusHost = v4.String()
					break
				}
			}
		}
	}
	nc.mgmtSubnet = nc.subnetBase + ".0/24"
	if profSubnet != nil && strings.Contains(*profSubnet, "/") {
		if _, _, err := net.ParseCIDR(*profSubnet); err == nil && strings.HasSuffix(*profSubnet, ".0/24") {
			nc.mgmtSubnet = *profSubnet
		}
	}
	nc.hubCoaIP = s.hubWGAddress()
	nc.profileReady = profReady
	return nc, nil
}

// EnrollEdge consumes an enrollment token and returns the flat key=value
// payload the seed script parses into globals. Every failure collapses to
// ErrEnrollRejected; the specific reason is logged and audited (EN-19).
func (s *Service) EnrollEdge(ctx context.Context, req EnrollRequest) (string, error) {
	raw := strings.TrimSpace(req.Token)
	if raw == "" || len(raw) > 128 {
		return "", s.reject(ctx, "missing or oversized token", uuid.Nil, uuid.Nil)
	}
	var (
		tokenID    uuid.UUID
		routerID   uuid.UUID
		orgID      uuid.UUID
		nasID      string
		expiresAt  time.Time
		consumedAt *time.Time
		revokedAt  *time.Time
	)
	err := s.pool.QueryRow(ctx, `
		SELECT id, router_id, org_id, nas_identifier, expires_at, consumed_at, revoked_at
		FROM syntropy_enrollment_org($1)
	`, hashEnrollToken(raw)).Scan(&tokenID, &routerID, &orgID, &nasID, &expiresAt, &consumedAt, &revokedAt)
	if err != nil {
		return "", s.reject(ctx, "unknown token", uuid.Nil, uuid.Nil)
	}
	// After the router id is known, before consumed_at and before any script body.
	if bootstrapFrozen(routerID) {
		slog.Warn("bootstrap frozen", "router_id", routerID, "component", "fleet")
		return "", ErrBootstrapFrozen
	}
	ctx = auth.WithResolvedOrg(ctx, orgID)
	if err := orgs.NewService(s.pool, nil).RequireActive(ctx, orgID); err != nil {
		if errors.Is(err, orgs.ErrNotActive) || errors.Is(err, orgs.ErrNotFound) {
			return "", s.reject(ctx, "organization not active", routerID, orgID)
		}
		return "", s.reject(ctx, "organization status unavailable", routerID, orgID)
	}
	// 30 per hour per org, only after the token row resolved an organization.
	// The per-IP 30/minute limiter already ran in the route. A denial does
	// not consume the token.
	if !ratelimit.AllowEnrollOrg(orgID) {
		return "", s.reject(ctx, "org rate limit", routerID, orgID)
	}
	if err := s.gate(ctx, orgID, platformbilling.ActEnroll); err != nil {
		return "", s.reject(ctx, "subscription", routerID, orgID)
	}
	now := time.Now()
	switch {
	case revokedAt != nil:
		return "", s.reject(ctx, "token revoked", routerID, orgID)
	case consumedAt != nil:
		return "", s.reject(ctx, "token already consumed", routerID, orgID)
	case now.After(expiresAt.Add(5 * time.Minute)): // small skew window (EN-13)
		return "", s.reject(ctx, "token expired", routerID, orgID)
	}
	// Lookup is by sha256 hash equality — the raw token never reaches a
	// comparison, which is the timing-safe shape for a DB-backed capability
	// token (EN-19).
	if strings.TrimSpace(req.UUID) != nasID {
		return "", s.reject(ctx, "router mismatch", routerID, orgID)
	}
	if err := validateEnrollPubkey(strings.TrimSpace(req.PubKey)); err != nil {
		return "", s.reject(ctx, "invalid pubkey: "+err.Error(), routerID, orgID)
	}

	r, err := s.GetRouter(ctx, orgID, routerID)
	if err != nil {
		return "", s.reject(ctx, "router lookup failed", routerID, orgID)
	}
	nc, err := s.enrollNetContext(ctx, orgID)
	if err != nil {
		return "", s.reject(ctx, "network context unavailable", routerID, orgID)
	}

	// Deliver-once semantics for the named admin password: it rides the
	// enroll response only when the enroll is itself the first secret
	// delivery (bootstrap_secrets_delivered_at still NULL) — RB-08.
	var preDelivered bool
	if err := s.pool.QueryRow(ctx,
		`SELECT bootstrap_secrets_delivered_at IS NOT NULL FROM routers WHERE id = $1`, routerID,
	).Scan(&preDelivered); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", s.reject(ctx, "router lookup failed", routerID, orgID)
	}
	adminUser, adminPass, adminErr := s.EnsureRouterAdminCredential(ctx, orgID, routerID)
	if adminErr != nil {
		adminUser, adminPass = "", ""
	}
	if preDelivered {
		// RB-08 deliver-once: the credential exists; never re-print it.
		adminPass = ""
	}
	edgeUser, edgePass, edgeErr := s.EnsureROSAPICredentials(ctx, routerID)
	if edgeErr != nil {
		return "", s.reject(ctx, "edge credentials unavailable", routerID, orgID)
	}
	macAuthPass, _ := s.EnsureMACAuthPassword(ctx, orgID, routerID)
	if !usableHubPublicKey(nc.hubPubKey) {
		return "", s.reject(ctx, "hub public key unavailable", routerID, orgID)
	}

	allowedIP := ""
	if r.WGAllowedIP != nil && strings.TrimSpace(*r.WGAllowedIP) != "" {
		allowedIP = *r.WGAllowedIP
		if !strings.Contains(allowedIP, "/") {
			allowedIP += "/32"
		}
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)

	if allowedIP == "" {
		base := nc.subnetBase
		if allowedIP, err = s.allocatePeerIPTx(ctx, tx, base); err != nil {
			return "", s.reject(ctx, "tunnel IP allocation failed", routerID, orgID)
		}
	}
	ipOnly := strings.Split(allowedIP, "/")[0]

	// Single-use: consume FIRST inside the TX and refuse on a lost race.
	tag, err := tx.Exec(ctx, `
		UPDATE enrollment_tokens SET consumed_at = NOW()
		WHERE id = $1 AND consumed_at IS NULL AND revoked_at IS NULL
	`, tokenID)
	if err != nil {
		return "", err
	}
	if tag.RowsAffected() != 1 {
		return "", s.reject(ctx, "token already consumed", routerID, orgID)
	}

	if _, err = tx.Exec(ctx, `
		UPDATE routers SET wg_public_key = $2, wg_allowed_ip = $3::inet, status = 'pending',
			bootstrap_secrets_delivered_at = COALESCE(bootstrap_secrets_delivered_at, NOW()),
			provision_stage = CASE
				WHEN stage_rank(provision_stage) < stage_rank('enrolled') THEN 'enrolled'
				ELSE provision_stage END,
			stage_detail = CASE
				WHEN stage_rank(provision_stage) < stage_rank('enrolled') THEN ''
				ELSE stage_detail END,
			stage_updated_at = CASE
				WHEN stage_rank(provision_stage) < stage_rank('enrolled') THEN NOW()
				ELSE stage_updated_at END,
			updated_at = NOW()
		WHERE id = $1
	`, routerID, strings.TrimSpace(req.PubKey), ipOnly); err != nil {
		return "", err
	}
	if _, err = tx.Exec(ctx, `
		UPDATE session_bindings SET wg_coa_target_ip = $2::inet, updated_at = NOW()
		WHERE nas_id = $1 AND wg_coa_target_ip IS DISTINCT FROM $2::inet
	`, routerID, ipOnly); err != nil {
		return "", err
	}
	if _, err = tx.Exec(ctx, `
		INSERT INTO wg_peers (router_id, org_id, public_key, allowed_ip, endpoint, persistent_keepalive)
		VALUES ($1,$2,$3,$4::inet,$5,25)
		ON CONFLICT (router_id) DO UPDATE SET
			public_key = EXCLUDED.public_key,
			allowed_ip = EXCLUDED.allowed_ip,
			endpoint = EXCLUDED.endpoint,
			updated_at = NOW()
	`, routerID, orgID, strings.TrimSpace(req.PubKey), ipOnly, s.wgEndpoint); err != nil {
		return "", err
	}
	// Catch-all argument is s.radiusSecret only. The org secret is not passed in.
	if err := s.writePlatformCatchAll(ctx, tx); err != nil {
		return "", err
	}
	if err := s.upsertTierANAS(ctx, tx, orgID, routerID, ipOnly, nasID, nc.orgSecret); err != nil {
		return "", err
	}
	// Register the hub peer BEFORE the commit. A hub failure rolls the TX
	// back, so the token stays unconsumed and the same paste can be re-run
	// once the hub is healthy. Before this, the token was consumed, the
	// router got a tunnel config, and the failure was only a warning line —
	// the router then polled confirm for ten minutes against a hub that
	// never knew its key.
	if s.hub == nil || !s.hub.Enabled() {
		return "", s.reject(ctx, "hub-agent not configured", routerID, orgID)
	}
	if live, kerr := s.hub.HubPublicKey(ctx); kerr == nil && strings.TrimSpace(live) != "" && strings.TrimSpace(live) != strings.TrimSpace(nc.hubPubKey) {
		return "", s.reject(ctx, "hub key mismatch: configured hub public key differs from the live hub", routerID, orgID)
	}
	if err := s.hub.UpsertPeer(ctx, strings.TrimSpace(req.PubKey), allowedIP, routerID.String(), orgID.String()); err != nil {
		slog.Error("enroll hub peer registration failed", "router_id", routerID, "error", err, "component", "fleet")
		return "", s.reject(ctx, "hub peer registration failed: "+err.Error(), routerID, orgID)
	}
	auditlog.RecordBestEffort(ctx, tx, auditlog.Event{
		OrgID:         &orgID,
		ActorType:     auditlog.ActorDevice,
		ActorDeviceID: &routerID,
		Action:        "router.enroll",
		EntityType:    "router",
		EntityID:      &routerID,
		Metadata: map[string]any{
			"board": telemetryStr(req.Board),
			"ros":   telemetryStr(req.ROMS),
		},
	})
	if err := tx.Commit(ctx); err != nil {
		// The hub peer was added for a router the DB never recorded; drop it.
		_ = s.hub.RemovePeer(ctx, strings.TrimSpace(req.PubKey))
		return "", err
	}
	s.storeEnrollInventory(ctx, routerID, req)
	hubPeerErr := ""

	radiusHost, authPort, acctPort := enrollRadiusTarget(s.hubWGAddress(), nc.radiusHost, nc.radiusAuthPort, nc.radiusAcctPort)
	resp := enrollResponseData{
		TunnelIP:        ipOnly,
		TunnelSubnet:    nc.mgmtSubnet,
		HubEndpointHost: nc.hubEndpointHost,
		HubEndpointPort: nc.hubEndpointPort,
		HubPubKey:       nc.hubPubKey,
		HubCoaIP:        nc.hubCoaIP,
		RadiusHost:      radiusHost,
		RadiusAuthPort:  authPort,
		RadiusAcctPort:  acctPort,
		RadiusSecret:    nc.orgSecret,
		EdgeUser:        edgeUser,
		EdgePassword:    edgePass,
		MacAuthPassword: macAuthPass,
		AdminUser:       adminUser,
		AdminPassword:   adminPass, // empty unless first issue (deliver-once, RB-08)
		SyslogHost:      s.syslogTarget(),
		HubPeerError:    hubPeerErr,
	}
	slog.Info("router enrolled", "router_id", routerID, "component", "fleet")
	return buildEnrollResponse(resp), nil
}

// syslogTarget is the hub syslog sink (RB-07) when enabled; the seed script
// guards on the empty value.
func (s *Service) syslogTarget() string {
	if !s.syslogEnabled {
		return ""
	}
	return s.hubWGAddress()
}

// enrollResponseData renders as flat key=value lines (EN-14): the RouterOS
// seed script parses flat lines reliably; JSON would need brittle escaping.
// Empty optional values are OMITTED — the script guards on the global being
// empty.
type enrollResponseData struct {
	TunnelIP        string
	TunnelSubnet    string
	HubEndpointHost string
	HubEndpointPort int
	HubPubKey       string
	HubCoaIP        string
	RadiusHost      string
	RadiusAuthPort  int
	RadiusAcctPort  int
	RadiusSecret    string
	EdgeUser        string
	EdgePassword    string
	MacAuthPassword string
	AdminUser       string
	AdminPassword   string
	SyslogHost      string
	HubPeerError    string
}

// buildEnrollResponse is pure so the wire format is testable.
func buildEnrollResponse(d enrollResponseData) string {
	var b strings.Builder
	write := func(k, v string) {
		if v == "" {
			return
		}
		fmt.Fprintf(&b, "%s=%s\n", k, v)
	}
	write("tunnel_ip", d.TunnelIP)
	write("tunnel_subnet", d.TunnelSubnet)
	write("hub_endpoint_host", d.HubEndpointHost)
	if d.HubEndpointPort > 0 {
		write("hub_endpoint_port", fmt.Sprintf("%d", d.HubEndpointPort))
	}
	write("hub_pubkey", d.HubPubKey)
	// Stage 1 is a lifeline only: RADIUS, MAC-auth, admin, CoA, and syslog
	// secrets stay server-side and are pushed in stage 2 over the tunnel.
	write("edge_user", d.EdgeUser)
	write("edge_password", d.EdgePassword)
	write("hub_peer_error", d.HubPeerError)
	write("config_version", "2")
	return b.String()
}

// storeEnrollInventory records the board/ROS/interface list the stage-1
// script reported so the stage-2 wizard can offer real ports, not a template.
func (s *Service) storeEnrollInventory(ctx context.Context, routerID uuid.UUID, req EnrollRequest) {
	if s.pool == nil {
		return
	}
	items := parseEnrollInterfaces(req.Interfaces)
	if strings.EqualFold(strings.TrimSpace(req.Wireless), "yes") {
		hasWifi := false
		for _, it := range items {
			t := strings.ToLower(it.Type)
			n := strings.ToLower(it.Name)
			if strings.Contains(t, "wlan") || strings.Contains(t, "wifi") || strings.HasPrefix(n, "wlan") || strings.HasPrefix(n, "wifi") {
				hasWifi = true
				break
			}
		}
		if !hasWifi {
			items = append(items, RouterInterface{Name: "wireless", Type: "wifi", Source: "enroll", Running: true})
		}
	}
	var raw []byte
	if len(items) > 0 {
		raw, _ = json.Marshal(items)
	}
	board := telemetryStr(req.Board)
	ros := telemetryStr(req.ROMS)
	if len(raw) == 0 && board == "" && ros == "" {
		return
	}
	_, _ = s.pool.Exec(ctx, `
		UPDATE routers SET
			last_interfaces = CASE WHEN $2::jsonb IS NULL THEN last_interfaces ELSE $2::jsonb END,
			last_interfaces_at = CASE WHEN $2::jsonb IS NULL THEN last_interfaces_at ELSE NOW() END,
			board_name = COALESCE(NULLIF($3, ''), board_name),
			os_version = COALESCE(NULLIF($4, ''), os_version),
			updated_at = NOW()
		WHERE id = $1
	`, routerID, raw, board, ros)
}

// parseEnrollInterfaces splits a comma-separated "name" or "name:type" list.
func parseEnrollInterfaces(raw string) []RouterInterface {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var items []RouterInterface
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		name, typ := part, ""
		if i := strings.IndexByte(part, ':'); i > 0 {
			name, typ = part[:i], part[i+1:]
		}
		name, typ = strings.TrimSpace(name), strings.TrimSpace(typ)
		if !ifaceRe.MatchString(name) {
			continue
		}
		if typ != "" && !ifaceRe.MatchString(typ) {
			typ = ""
		}
		items = append(items, RouterInterface{
			Name: name, Type: typ, Source: "enroll", Running: true,
			IsWANCandidate: strings.EqualFold(name, "ether1"),
		})
	}
	return items
}

// reject collapses every internal failure to ErrEnrollRejected (the device
// never learns why) while logging and auditing the specific reason.
func (s *Service) reject(ctx context.Context, reason string, routerID, orgID uuid.UUID) error {
	slog.Warn("enrollment rejected", "reason", reason, "router_id", routerID, "component", "fleet")
	code := "ENROLL_REJECTED"
	switch {
	// Hub cases first: their reasons can carry upstream text.
	case strings.Contains(reason, "hub-agent not configured"):
		code = "HUB_UNAVAILABLE"
	case strings.Contains(reason, "hub peer registration failed"):
		code = "HUB_PEER_FAILED"
	case strings.Contains(reason, "hub key mismatch"), strings.Contains(reason, "hub public key unavailable"):
		code = "HUB_KEY_INVALID"
	case strings.Contains(reason, "token expired"):
		code = "TOKEN_EXPIRED"
	case strings.Contains(reason, "already consumed"):
		code = "TOKEN_CONSUMED"
	case strings.Contains(reason, "token revoked"):
		code = "TOKEN_REVOKED"
	case strings.Contains(reason, "unknown token"):
		code = "TOKEN_UNKNOWN"
	case strings.Contains(reason, "missing"):
		code = "TOKEN_MISSING"
	case strings.Contains(reason, "mismatch"):
		code = "ROUTER_MISMATCH"
	case strings.Contains(reason, "pubkey"):
		code = "PUBKEY_INVALID"
	case strings.Contains(reason, "rate limit"):
		code = "RATE_LIMITED"
	}
	if routerID != uuid.Nil && orgID != uuid.Nil {
		auditlog.RecordStandalone(auth.WithResolvedOrg(ctx, orgID), s.pool, auditlog.Event{
			OrgID:         &orgID,
			ActorType:     auditlog.ActorDevice,
			ActorDeviceID: &routerID,
			Action:        "router.enroll.rejected",
			EntityType:    "router",
			EntityID:      &routerID,
			Outcome:       auditlog.OutcomeDenied,
			Reason:        "ENROLL_" + code,
			Metadata:      map[string]any{"reason": reason},
		})
	}
	return EnrollRejection{Err: ErrEnrollRejected, Reason: code}
}

// enrollRadiusTarget picks the /radius address and ports for an enrolled
// router. Over the tunnel the hub DNATs only 1812/1813 to FreeRADIUS; the
// profile ports are the public host mapping (lab: 1822/1823) and silently
// black-hole accounting when sent to the hub address.
func enrollRadiusTarget(hubAddr, publicHost string, auth, acct int) (string, int, int) {
	if h := strings.TrimSpace(hubAddr); h != "" {
		return h, TunnelRadiusAuthPort, TunnelRadiusAcctPort
	}
	return publicHost, auth, acct
}
