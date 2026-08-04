package fleet

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/kms"
	"golang.org/x/crypto/curve25519"
)

var (
	ErrNotFound     = errors.New("not found")
	ErrConflict     = errors.New("conflict")
	ErrForbidden    = errors.New("forbidden")
	ErrInvalidInput = errors.New("invalid input")
)

var portalSlugRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,62}[a-z0-9]$`)

// Service manages sites and routers.
type Service struct {
	pool           *pgxpool.Pool
	kms            kms.Provider
	hub            *HubClient
	radiusHost     string
	wgEndpoint     string
	wgHubPublicKey string
	portalHost     string
	apiBase        string
	wgSubnetBase   string // e.g. 10.66.0
}

// NewService constructs fleet Service.
func NewService(pool *pgxpool.Pool, provider kms.Provider, hub *HubClient, radiusHost, wgEndpoint, wgHubPub, portalHost, apiBase string) *Service {
	return &Service{
		pool: pool, kms: provider, hub: hub,
		radiusHost: radiusHost, wgEndpoint: wgEndpoint, wgHubPublicKey: wgHubPub,
		portalHost: portalHost, apiBase: apiBase, wgSubnetBase: "10.66.0",
	}
}

// Site is a physical location.
type Site struct {
	ID        uuid.UUID `json:"id"`
	OrgID     uuid.UUID `json:"org_id"`
	Name      string    `json:"name"`
	Timezone  string    `json:"timezone"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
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
	var site Site
	err := s.pool.QueryRow(ctx, `
		INSERT INTO sites (org_id, name, timezone) VALUES ($1,$2,$3)
		RETURNING id, org_id, name, timezone, created_at, updated_at
	`, orgID, name, tz).Scan(&site.ID, &site.OrgID, &site.Name, &site.Timezone, &site.CreatedAt, &site.UpdatedAt)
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
		SELECT id, org_id, name, timezone, created_at, updated_at FROM sites
		WHERE org_id = $1 ORDER BY name
	`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Site
	for rows.Next() {
		var site Site
		if err := rows.Scan(&site.ID, &site.OrgID, &site.Name, &site.Timezone, &site.CreatedAt, &site.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, site)
	}
	return out, rows.Err()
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
func (s *Service) CreateRouter(ctx context.Context, orgID uuid.UUID, role auth.Role, req CreateRouterRequest) (Router, error) {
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
		       wg_public_key, wg_allowed_ip::text, status, last_handshake_at, created_at, updated_at
		FROM routers WHERE id = $1 AND org_id = $2
	`, routerID, orgID).Scan(
		&r.ID, &r.OrgID, &r.SiteID, &r.Name, &r.PortalSlug, &r.NasIdentifier, &r.EnforcementMode, &r.HotspotLoginBaseURL,
		&r.WGPublicKey, &r.WGAllowedIP, &r.Status, &r.LastHandshakeAt, &r.CreatedAt, &r.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Router{}, ErrNotFound
	}
	return r, err
}

// BootstrapResult is one-time secret bundle.
type BootstrapResult struct {
	RouterID            uuid.UUID  `json:"router_id"`
	NasIdentifier       string     `json:"nas_identifier"`
	PortalSlug          string     `json:"portal_slug"`
	RSC                 string     `json:"rsc"`
	WireGuard           WGOnce     `json:"wireguard"`
	Radius              RadiusOnce `json:"radius"`
	HotspotLoginBaseURL *string    `json:"hotspot_login_base_url,omitempty"`
	Warnings            []string   `json:"warnings"`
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

// Bootstrap generates keys, materializes NAS, returns .rsc once.
func (s *Service) Bootstrap(ctx context.Context, orgID, routerID, actor uuid.UUID, role auth.Role) (BootstrapResult, error) {
	if !auth.CanWriteOrg(role) {
		return BootstrapResult{}, ErrForbidden
	}
	r, err := s.GetRouter(ctx, orgID, routerID)
	if err != nil {
		return BootstrapResult{}, err
	}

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
	secretBytes, err := s.kms.Decrypt(kms.Envelope{Ciphertext: ct, DEKWrapped: dek, KeyID: keyID, KeyVersion: keyVer})
	if err != nil {
		return BootstrapResult{}, err
	}
	radiusSecret := base64.RawURLEncoding.EncodeToString(secretBytes)
	if len(radiusSecret) > 64 {
		radiusSecret = radiusSecret[:64]
	}

	// WireGuard keypair (curve25519)
	var priv [32]byte
	if _, err := rand.Read(priv[:]); err != nil {
		return BootstrapResult{}, err
	}
	// clamp private key
	priv[0] &= 248
	priv[31] &= 127
	priv[31] |= 64
	var pub [32]byte
	curve25519.ScalarBaseMult(&pub, &priv)
	privB64 := base64.StdEncoding.EncodeToString(priv[:])
	pubB64 := base64.StdEncoding.EncodeToString(pub[:])

	// Allocate allowed IP from router count
	var n int
	_ = s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM routers WHERE org_id = $1`, orgID).Scan(&n)
	allowedIP := fmt.Sprintf("%s.%d/32", s.wgSubnetBase, 2+n%250)

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return BootstrapResult{}, err
	}
	defer tx.Rollback(ctx)

	_, err = tx.Exec(ctx, `
		UPDATE routers SET wg_public_key = $2, wg_allowed_ip = $3::inet, status = 'pending', updated_at = NOW()
		WHERE id = $1
	`, routerID, pubB64, strings.TrimSuffix(allowedIP, "/32")+"/32")
	if err != nil {
		// try without cidr cast issues
		ipOnly := strings.Split(allowedIP, "/")[0]
		_, err = tx.Exec(ctx, `
			UPDATE routers SET wg_public_key = $2, wg_allowed_ip = $3::inet, status = 'pending', updated_at = NOW()
			WHERE id = $1
		`, routerID, pubB64, ipOnly)
		if err != nil {
			return BootstrapResult{}, err
		}
		allowedIP = ipOnly + "/32"
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO wg_peers (router_id, org_id, public_key, allowed_ip, endpoint, persistent_keepalive)
		VALUES ($1,$2,$3,$4::inet,$5,25)
		ON CONFLICT (router_id) DO UPDATE SET
			public_key = EXCLUDED.public_key,
			allowed_ip = EXCLUDED.allowed_ip,
			endpoint = EXCLUDED.endpoint,
			updated_at = NOW()
	`, routerID, orgID, pubB64, strings.Split(allowedIP, "/")[0], s.wgEndpoint)
	if err != nil {
		return BootstrapResult{}, err
	}

	// Dual-store: FreeRADIUS nas operational plaintext
	_, _ = tx.Exec(ctx, `DELETE FROM nas WHERE shortname = $1`, r.NasIdentifier)
	_, err = tx.Exec(ctx, `
		INSERT INTO nas (nasname, shortname, type, secret, description, org_id, router_id)
		VALUES ($1,$2,'other',$3,$4,$5,$6)
	`, r.NasIdentifier, r.NasIdentifier, radiusSecret, r.Name, orgID, routerID)
	if err != nil {
		return BootstrapResult{}, err
	}

	_, _ = tx.Exec(ctx, `
		INSERT INTO audit_logs (org_id, actor_user_id, actor_type, action, entity_type, entity_id)
		VALUES ($1,$2,'user','router.bootstrap','router',$3)
	`, orgID, actor, routerID)

	if err := tx.Commit(ctx); err != nil {
		return BootstrapResult{}, err
	}

	// Notify hub-agent (best-effort)
	_ = s.hub.UpsertPeer(ctx, pubB64, allowedIP, routerID.String(), orgID.String())

	hubPub := s.wgHubPublicKey
	if hubPub == "" {
		hubPub = "HUB_PUBLIC_KEY_CONFIGURE_ME"
	}
	hotspot := ""
	if r.HotspotLoginBaseURL != nil {
		hotspot = *r.HotspotLoginBaseURL
	}
	rsc := RenderRSC(BootstrapParams{
		NasIdentifier:       r.NasIdentifier,
		PortalSlug:          r.PortalSlug,
		RadiusHost:          s.radiusHost,
		RadiusSecret:        radiusSecret,
		WGPrivateKey:        privB64,
		WGPublicKey:         pubB64,
		WGEndpoint:          s.wgEndpoint,
		WGAllowedIP:         allowedIP,
		WGHubPublicKey:      hubPub,
		HotspotLoginBase:    hotspot,
		PortalHost:          hostFromURL(s.portalHost),
		APIPublicBase:       s.apiBase,
		PersistentKeepalive: 25,
	})

	return BootstrapResult{
		RouterID:      r.ID,
		NasIdentifier: r.NasIdentifier,
		PortalSlug:    r.PortalSlug,
		RSC:           rsc,
		WireGuard: WGOnce{
			PrivateKeyOnce:      privB64,
			PublicKey:           pubB64,
			Endpoint:            s.wgEndpoint,
			AllowedIP:           allowedIP,
			PersistentKeepalive: 25,
		},
		Radius: RadiusOnce{
			Server:        s.radiusHost,
			AuthPort:      1812,
			AcctPort:      1813,
			SecretOnce:    radiusSecret,
			NasIdentifier: r.NasIdentifier,
		},
		HotspotLoginBaseURL: r.HotspotLoginBaseURL,
		Warnings:            []string{"Secrets are shown once. Store offline.", "Lab hub-agent may be insecure token mode."},
	}, nil
}

// ResolveRouterBySlug for portal.
func (s *Service) ResolveRouterBySlug(ctx context.Context, slug string) (Router, string, error) {
	var r Router
	var siteName string
	err := s.pool.QueryRow(ctx, `
		SELECT r.id, r.org_id, r.site_id, r.name, r.portal_slug, r.nas_identifier, r.enforcement_mode,
		       r.hotspot_login_base_url, r.wg_public_key, r.wg_allowed_ip::text, r.status, r.last_handshake_at,
		       r.created_at, r.updated_at, s.name
		FROM routers r
		JOIN sites s ON s.id = r.site_id
		WHERE r.portal_slug = $1 AND r.status <> 'disabled'
	`, slug).Scan(
		&r.ID, &r.OrgID, &r.SiteID, &r.Name, &r.PortalSlug, &r.NasIdentifier, &r.EnforcementMode,
		&r.HotspotLoginBaseURL, &r.WGPublicKey, &r.WGAllowedIP, &r.Status, &r.LastHandshakeAt,
		&r.CreatedAt, &r.UpdatedAt, &siteName,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Router{}, "", ErrNotFound
	}
	return r, siteName, err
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
