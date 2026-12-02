package fleet

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/salanium/syntropy/services/api/internal/auditlog"
	"github.com/salanium/syntropy/services/api/internal/auth"
)

// SetupState is the wizard progress machine.
type SetupState string

const (
	SetupDraft           SetupState = "draft"
	SetupDetailsSaved    SetupState = "details_saved"
	SetupBootstrapIssued SetupState = "bootstrap_issued"
	SetupTunnelPending   SetupState = "tunnel_pending"
	SetupOnline          SetupState = "online"
	SetupServicesDraft   SetupState = "services_draft"
	SetupServicesApplied SetupState = "services_applied"
	SetupFailed          SetupState = "setup_failed"
	SetupApplyFailed     SetupState = "apply_failed"
)

// SetupStateResponse is GET /v1/routers/{id}/setup-state.
type SetupStateResponse struct {
	RouterID            uuid.UUID         `json:"router_id"`
	SetupState          string            `json:"setup_state"`
	Online              bool              `json:"online"`
	AllowOfflineConfig  bool              `json:"allow_offline_config"`
	CanConfigureNetwork bool              `json:"can_configure_network"`
	StepHint            string            `json:"step_hint"` // details | provisioning | network | done
	Name                string            `json:"name"`
	PortalSlug          string            `json:"portal_slug"`
	Location            *string           `json:"location,omitempty"`
	Description         *string           `json:"description,omitempty"`
	HotspotDNSName      *string           `json:"hotspot_dns_name,omitempty"`
	WANInterface        string            `json:"wan_interface"`
	NasIdentifier       string            `json:"nas_identifier"`
	WGAllowedIP         *string           `json:"wg_allowed_ip,omitempty"`
	LastHandshakeAt     *time.Time        `json:"last_handshake_at,omitempty"`
	DesiredConfig       json.RawMessage   `json:"desired_network_config,omitempty"`
	LastApplyReport     []ApplyReportItem `json:"last_apply_report,omitempty"`
	Guidance            []string          `json:"guidance"`
}

// PatchRouterRequest is PATCH /v1/routers/{id}.
type PatchRouterRequest struct {
	Name                *string `json:"name"`
	Location            *string `json:"location"`
	Description         *string `json:"description"`
	HotspotDNSName      *string `json:"hotspot_dns_name"`
	PortalSlug          *string `json:"portal_slug"`
	HotspotLoginBaseURL *string `json:"hotspot_login_base_url"`
	WANInterface        *string `json:"wan_interface"`
	AllowOfflineConfig  *bool   `json:"allow_offline_config"`
	EnforcementMode     *string `json:"enforcement_mode"`
	Status              *string `json:"status"`
}

// ConfigJob is a Phase-B apply job.
type ConfigJob struct {
	ID           uuid.UUID         `json:"id"`
	RouterID     uuid.UUID         `json:"router_id"`
	Status       string            `json:"status"`
	ResultReport []ApplyReportItem `json:"result_report,omitempty"`
	ErrorMessage *string           `json:"error_message,omitempty"`
	ApplyRSC     string            `json:"apply_rsc,omitempty"`
	ZeroTouch    *ZeroTouchBundle  `json:"zero_touch,omitempty"`
	CreatedAt    time.Time         `json:"created_at"`
	FinishedAt   *time.Time        `json:"finished_at,omitempty"`
}

// InterfacesResponse is GET /v1/routers/{id}/interfaces.
type InterfacesResponse struct {
	RouterID     uuid.UUID         `json:"router_id"`
	Online       bool              `json:"online"`
	Source       string            `json:"source"`
	WANInterface string            `json:"wan_interface"`
	Items        []RouterInterface `json:"items"`
	DetectedAt   time.Time         `json:"detected_at"`
	Message      string            `json:"message,omitempty"`
}

// GetSetupState returns wizard resume state + guidance.
func (s *Service) GetSetupState(ctx context.Context, orgID, routerID uuid.UUID) (SetupStateResponse, error) {
	r, err := s.GetRouter(ctx, orgID, routerID)
	if err != nil {
		return SetupStateResponse{}, err
	}
	st, err := s.GetRouterStatus(ctx, orgID, routerID)
	if err != nil {
		return SetupStateResponse{}, err
	}

	// Promote setup_state when tunnel is online
	setupState := r.SetupState
	if setupState == "" {
		setupState = string(SetupDraft)
	}
	if st.Online && (setupState == string(SetupBootstrapIssued) || setupState == string(SetupTunnelPending) || setupState == string(SetupDetailsSaved)) {
		setupState = string(SetupOnline)
		_, _ = s.pool.Exec(ctx, `UPDATE routers SET setup_state = $2, updated_at = NOW() WHERE id = $1`, routerID, setupState)
	}

	canNet := st.Online || r.AllowOfflineConfig
	step := "details"
	switch setupState {
	case string(SetupDraft):
		step = "details"
	case string(SetupDetailsSaved):
		step = "provisioning"
	case string(SetupBootstrapIssued), string(SetupTunnelPending):
		step = "provisioning"
	case string(SetupOnline), string(SetupServicesDraft), string(SetupApplyFailed):
		step = "network"
	case string(SetupServicesApplied):
		step = "done"
	default:
		if st.Online {
			step = "network"
		} else if r.BootstrapMode != nil {
			step = "provisioning"
		}
	}

	guidance := []string{
		"Paste the zero-touch command into MikroTik New Terminal after generating the script.",
		"Stay on Provisioning until status shows Online — that means the management tunnel is up.",
		"Never put your internet (WAN) port on the customer bridge.",
		"After Apply, phones on selected ports should get DHCP and open the captive portal.",
	}
	if !st.Online {
		guidance = append(guidance,
			"Still offline? Check WAN IP (/ip dhcp-client print), DNS (/ping 1.1.1.1), and UDP to the WireGuard hub.",
		)
	}

	out := SetupStateResponse{
		RouterID:            r.ID,
		SetupState:          setupState,
		Online:              st.Online,
		AllowOfflineConfig:  r.AllowOfflineConfig,
		CanConfigureNetwork: canNet,
		StepHint:            step,
		Name:                r.Name,
		PortalSlug:          r.PortalSlug,
		Location:            r.Location,
		Description:         r.Description,
		HotspotDNSName:      r.HotspotDNSName,
		WANInterface:        r.WANInterface,
		NasIdentifier:       r.NasIdentifier,
		WGAllowedIP:         r.WGAllowedIP,
		LastHandshakeAt:     r.LastHandshakeAt,
		DesiredConfig:       r.DesiredNetworkConfig,
		LastApplyReport:     r.LastApplyReport,
		Guidance:            guidance,
	}
	if out.WANInterface == "" {
		out.WANInterface = "ether1"
	}
	return out, nil
}

// PatchRouter updates identity / setup fields.
func (s *Service) PatchRouter(ctx context.Context, orgID, routerID, byUser uuid.UUID, role auth.Role, req PatchRouterRequest) (Router, error) {
	if !auth.CanWriteOrg(role) {
		return Router{}, ErrForbidden
	}
	r, err := s.GetRouter(ctx, orgID, routerID)
	if err != nil {
		return Router{}, err
	}

	name := r.Name
	if req.Name != nil {
		name = strings.TrimSpace(*req.Name)
		if name == "" {
			return Router{}, fmt.Errorf("%w: name required", ErrInvalidInput)
		}
	}
	portal := r.PortalSlug
	if req.PortalSlug != nil {
		portal = strings.TrimSpace(*req.PortalSlug)
		if !portalSlugRE.MatchString(portal) {
			return Router{}, fmt.Errorf("%w: invalid portal_slug", ErrInvalidInput)
		}
	}
	mode := r.EnforcementMode
	if req.EnforcementMode != nil {
		mode = *req.EnforcementMode
		if mode != "radius" && mode != "socket" {
			return Router{}, fmt.Errorf("%w: invalid enforcement_mode", ErrInvalidInput)
		}
	}
	wan := r.WANInterface
	if wan == "" {
		wan = "ether1"
	}
	if req.WANInterface != nil {
		wan = strings.TrimSpace(*req.WANInterface)
		if wan == "" || strings.ContainsAny(wan, " \t\n\";\\") {
			return Router{}, fmt.Errorf("%w: invalid wan_interface", ErrInvalidInput)
		}
	}
	allowOffline := r.AllowOfflineConfig
	if req.AllowOfflineConfig != nil {
		allowOffline = *req.AllowOfflineConfig
	}
	status := r.Status
	if req.Status != nil {
		st := strings.TrimSpace(*req.Status)
		switch st {
		case "disabled":
			status = "disabled"
		case "offline", "pending":
			// Re-enable a disabled router. Handshake telemetry will flip to online.
			if r.Status == "disabled" {
				status = st
			}
		default:
			return Router{}, fmt.Errorf("%w: status must be disabled, offline, or pending", ErrInvalidInput)
		}
	}

	var loc, desc, dns, hsLogin *string
	if req.Location != nil {
		v := strings.TrimSpace(*req.Location)
		loc = &v
	} else {
		loc = r.Location
	}
	if req.Description != nil {
		v := strings.TrimSpace(*req.Description)
		desc = &v
	} else {
		desc = r.Description
	}
	if req.HotspotDNSName != nil {
		v := strings.TrimSpace(*req.HotspotDNSName)
		// Validated here, not just at bootstrap: the value is stored, then
		// interpolated into the hotspot profile, so a bad save should fail now.
		if v != "" && net.ParseIP(v) == nil && !hostnameRe.MatchString(v) {
			return Router{}, fmt.Errorf(
				"%w: hotspot_dns_name %q must be a dotted domain such as login.hotspot",
				ErrInvalidInput, v,
			)
		}
		dns = &v
	} else {
		dns = r.HotspotDNSName
	}
	if req.HotspotLoginBaseURL != nil {
		v := strings.TrimSpace(*req.HotspotLoginBaseURL)
		hsLogin = &v
	} else {
		hsLogin = r.HotspotLoginBaseURL
	}

	setupState := r.SetupState
	if setupState == "" || setupState == string(SetupDraft) {
		setupState = string(SetupDetailsSaved)
	}

	var out Router
	err = s.pool.QueryRow(ctx, `
		UPDATE routers SET
			name = $3,
			portal_slug = $4,
			enforcement_mode = $5,
			location = $6,
			description = $7,
			hotspot_dns_name = $8,
			hotspot_login_base_url = $9,
			wan_interface = $10,
			allow_offline_config = $11,
			status = $13,
			setup_state = CASE
				WHEN setup_state IN ('draft', '') OR setup_state IS NULL THEN $12
				ELSE setup_state
			END,
			updated_at = NOW()
		WHERE id = $1 AND org_id = $2
		RETURNING id, org_id, site_id, name, portal_slug, nas_identifier, enforcement_mode,
		          hotspot_login_base_url, wg_public_key, wg_allowed_ip::text, status, last_handshake_at,
		          created_at, updated_at, location, description, hotspot_dns_name, wan_interface,
		          setup_state, allow_offline_config, desired_network_config, last_apply_report,
		          bootstrap_mode, setup_completed_at
	`, routerID, orgID, name, portal, mode, loc, desc, dns, hsLogin, wan, allowOffline, setupState, status).Scan(
		&out.ID, &out.OrgID, &out.SiteID, &out.Name, &out.PortalSlug, &out.NasIdentifier, &out.EnforcementMode,
		&out.HotspotLoginBaseURL, &out.WGPublicKey, &out.WGAllowedIP, &out.Status, &out.LastHandshakeAt,
		&out.CreatedAt, &out.UpdatedAt, &out.Location, &out.Description, &out.HotspotDNSName, &out.WANInterface,
		&out.SetupState, &out.AllowOfflineConfig, &out.DesiredNetworkConfig, &out.LastApplyReportRaw,
		&out.BootstrapMode, &out.SetupCompletedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Router{}, ErrNotFound
	}
	if err != nil {
		if strings.Contains(err.Error(), "unique") || strings.Contains(err.Error(), "duplicate") {
			return Router{}, ErrConflict
		}
		return Router{}, err
	}
	out.LastApplyReport = decodeApplyReport(out.LastApplyReportRaw)
	out.AntiSharing = AntiSharingEnabled(out.DesiredNetworkConfig)
	if (r.Status == "disabled") != (out.Status == "disabled") {
		s.enqueueSiteNASRefresh(ctx, orgID, out.SiteID)
	}
	auditlog.RecordStandalone(ctx, s.pool, auditlog.Event{
		OrgID:       &orgID,
		ActorUserID: &byUser,
		Action:      "router.patch",
		EntityType:  "router",
		EntityID:    &routerID,
		Metadata: map[string]any{
			"name":        out.Name,
			"portal_slug": out.PortalSlug,
			"status":      out.Status,
		},
	})
	return out, nil
}

// ListInterfaces returns live/cached/template ports for Phase B.
func (s *Service) ListInterfaces(ctx context.Context, orgID, routerID uuid.UUID, role auth.Role) (InterfacesResponse, error) {
	_ = role // any authenticated org principal may detect ports
	r, err := s.GetRouter(ctx, orgID, routerID)
	if err != nil {
		return InterfacesResponse{}, err
	}
	st, err := s.GetRouterStatus(ctx, orgID, routerID)
	if err != nil {
		return InterfacesResponse{}, err
	}
	wan := r.WANInterface
	if wan == "" {
		wan = "ether1"
	}

	// Prefer hub-agent live inventory when online
	if st.Online && r.WGAllowedIP != nil && s.hub.Enabled() {
		rosUser, rosPass, _ := s.EnsureROSAPICredentials(ctx, routerID)
		items, err := s.hub.ListInterfaces(ctx, strings.Split(*r.WGAllowedIP, "/")[0], rosUser, rosPass)
		if err == nil && len(items) > 0 {
			src := "live"
			msg := fmt.Sprintf("Found %d interfaces from router", len(items))
			for i := range items {
				items[i].IsWANCandidate = items[i].Name == wan
				switch items[i].Source {
				case "lab_template":
					src = "lab_template"
					msg = "Lab inventory template (not read from the router). Enable live ROS or use cached ports."
				case "":
					items[i].Source = "hub"
				}
			}
			body, _ := json.Marshal(items)
			_, _ = s.pool.Exec(ctx, `
				UPDATE routers SET last_interfaces = $2::jsonb, last_interfaces_at = NOW(), updated_at = NOW()
				WHERE id = $1
			`, routerID, string(body))
			return InterfacesResponse{
				RouterID: routerID, Online: true, Source: src, WANInterface: wan,
				Items: items, DetectedAt: time.Now().UTC(),
				Message: msg,
			}, nil
		}
	}

	// Cached
	if len(r.LastInterfaces) > 0 {
		var items []RouterInterface
		if json.Unmarshal(r.LastInterfaces, &items) == nil && len(items) > 0 {
			for i := range items {
				items[i].IsWANCandidate = items[i].Name == wan
				items[i].Source = "cached"
			}
			at := time.Now().UTC()
			if r.LastInterfacesAt != nil {
				at = *r.LastInterfacesAt
			}
			return InterfacesResponse{
				RouterID: routerID, Online: st.Online, Source: "cached", WANInterface: wan,
				Items: items, DetectedAt: at,
				Message: "Showing last detected interfaces. Refresh when the router is online for live data.",
			}, nil
		}
	}

	// Default template
	items := DefaultInterfaceInventory(wan)
	body, _ := json.Marshal(items)
	_, _ = s.pool.Exec(ctx, `
		UPDATE routers SET last_interfaces = $2::jsonb, last_interfaces_at = NOW(), updated_at = NOW()
		WHERE id = $1
	`, routerID, string(body))
	msg := "Using default MikroTik port template. Connect the tunnel and detect again for live interfaces."
	if st.Online {
		msg = "Router online but live inventory unavailable — using default template. You can still select ports and Apply."
	}
	return InterfacesResponse{
		RouterID: routerID, Online: st.Online, Source: "default_template", WANInterface: wan,
		Items: items, DetectedAt: time.Now().UTC(), Message: msg,
	}, nil
}

// Config job statuses. `succeeded`/`failed` are honest push outcomes;
// `pending_zero_touch` means the operator must paste the fallback command.
const (
	ConfigJobSucceeded        = "succeeded"
	ConfigJobFailed           = "failed"
	ConfigJobPendingZeroTouch = "pending_zero_touch"
)

// ApplyNetworkConfig creates a Phase-B job, builds typed ops, attempts the
// live push over WG (hub-agent → RouterOS API), and always persists the
// ops-derived RSC + zero-touch bundle as fallback. Failure is reported
// honestly — there is no silent success path.
func (s *Service) ApplyNetworkConfig(ctx context.Context, orgID, routerID, actor uuid.UUID, role auth.Role, req NetworkConfigRequest) (ConfigJob, error) {
	if !auth.CanWriteOrg(role) {
		return ConfigJob{}, ErrForbidden
	}
	r, err := s.GetRouter(ctx, orgID, routerID)
	if err != nil {
		return ConfigJob{}, err
	}
	st, err := s.GetRouterStatus(ctx, orgID, routerID)
	if err != nil {
		return ConfigJob{}, err
	}
	if !st.Online && !r.AllowOfflineConfig {
		return ConfigJob{}, fmt.Errorf("%w: router must be online before applying network config (or enable allow_offline_config)", ErrInvalidInput)
	}
	if req.WANInterface == "" {
		req.WANInterface = r.WANInterface
	}
	if req.WANInterface == "" {
		req.WANInterface = "ether1"
	}
	if req.Hotspot.DNSName == "" && r.HotspotDNSName != nil {
		req.Hotspot.DNSName = *r.HotspotDNSName
	}
	// An empty selection used to delete every syntropy-hs-port and then
	// fail the gateway add. Refuse before any router op runs.
	if len(filterBridgePorts(req.Bridge.Ports, req.WANInterface)) == 0 {
		return ConfigJob{}, fmt.Errorf("%w: select at least one LAN port before applying network config", ErrInvalidInput)
	}
	uplinks, err := s.listAccessPointUplinks(ctx, orgID, routerID)
	if err != nil {
		return ConfigJob{}, err
	}
	req.AccessPointUplinks = uplinks

	ops := NetworkConfigOps(req, r.NasIdentifier)
	if err := ValidateInputChainPlan(ops); err != nil {
		// Never push (or render) a plan that could cut the tunnel.
		return ConfigJob{}, fmt.Errorf("network config plan refused: %w", err)
	}
	rsc, report := RenderNetworkConfigRSC(req, r.NasIdentifier)
	payload, _ := json.Marshal(req)

	jobID := uuid.New()
	tokenBytes := make([]byte, 24)
	if _, err := rand.Read(tokenBytes); err != nil {
		return ConfigJob{}, err
	}
	pathToken := base64.RawURLEncoding.EncodeToString(tokenBytes)
	expires := time.Now().UTC().Add(72 * time.Hour)
	base := trimSlash(s.apiBase)
	downloadURL := fmt.Sprintf("%s/v1/network-config/%s/rsc", base, pathToken)

	https := strings.HasPrefix(downloadURL, "https://")
	zeroTouch := FetchImportCommand(downloadURL, "syntropy-network.rsc", req.WANInterface, https)

	status := ConfigJobPendingZeroTouch
	var errMsg *string

	// Attempt the live push when the tunnel is up.
	if st.Online && r.WGAllowedIP != nil && s.hub.Enabled() {
		rosUser, rosPass, credErr := s.EnsureROSAPICredentials(ctx, routerID)
		switch {
		case credErr != nil || rosPass == "":
			// Pre-000014 bootstraps have no stored ROS creds → offline-path.
			msg := "router API credentials unavailable for push; use the zero-touch command"
			errMsg = &msg
			status = ConfigJobPendingZeroTouch
		default:
			res, pushErr := s.hub.ApplyOps(ctx, strings.Split(*r.WGAllowedIP, "/")[0], rosUser, rosPass, ops)
			switch {
			case pushErr != nil:
				msg := "config push failed: " + pushErr.Error()
				if isTunnelTimeout(pushErr.Error()) {
					msg = "the router did not answer over the management tunnel (" + pushErr.Error() + "). Check it is online, then press Apply again; every step is safe to repeat."
				}
				errMsg = &msg
				status = ConfigJobFailed
			default:
				for _, pr := range res {
					if pr.OK {
						continue
					}
					item := ApplyReportItem{
						Code:    fmt.Sprintf("push_op_%d", pr.Index),
						Message: fmt.Sprintf("op %d (%s %s): %s", pr.Index, pr.Menu, pr.Action, pr.Error),
						OK:      false,
					}
					report = append(report, item)
					if errMsg == nil {
						msg := fmt.Sprintf("op %d (%s %s) failed on router: %s", pr.Index, pr.Menu, pr.Action, pr.Error)
						if isTunnelTimeout(pr.Error) {
							msg = fmt.Sprintf("the router stopped answering over the management tunnel at op %d (%s %s): %s. It may be partly configured. Check it is online, then press Apply again; every step is safe to repeat.", pr.Index, pr.Menu, pr.Action, pr.Error)
						}
						errMsg = &msg
					}
					status = ConfigJobFailed
				}
				if status != ConfigJobFailed {
					status = ConfigJobSucceeded
				} else if len(res) < len(ops) {
					msg2 := *errMsg + " (remaining ops not attempted)"
					errMsg = &msg2
				}
			}
		}
	}

	now := time.Now().UTC()
	reportJSON, _ := json.Marshal(report)

	var finishedAt any
	if status != ConfigJobPendingZeroTouch {
		finishedAt = now
	}

	_, err = s.pool.Exec(ctx, `
		INSERT INTO router_config_jobs (
			id, org_id, router_id, requested_by, status, payload, apply_rsc, zero_touch_cmd,
			download_url, path_token, result_report, error_message, expires_at, started_at, finished_at
		) VALUES ($1,$2,$3,$4,$5,$6::jsonb,$7,$8,$9,$10,$11::jsonb,$12,$13,$14,$15)
	`, jobID, orgID, routerID, actor, status, string(payload), rsc, zeroTouch, downloadURL, pathToken,
		string(reportJSON), errMsg, expires, now, finishedAt)
	if err != nil {
		return ConfigJob{}, err
	}

	// Wizard state follows the honest outcome.
	newSetupState := ""
	setupCompleted := false
	switch status {
	case ConfigJobSucceeded:
		newSetupState = string(SetupServicesApplied)
		setupCompleted = true
	case ConfigJobFailed:
		newSetupState = string(SetupApplyFailed)
	default:
		// pending_zero_touch keeps prior wizard state until the operator pastes.
		newSetupState = r.SetupState
	}

	_, _ = s.pool.Exec(ctx, `
		UPDATE routers SET
			desired_network_config = $2::jsonb,
			last_apply_report = $3::jsonb,
			setup_state = CASE WHEN $4 <> '' THEN $4 ELSE setup_state END,
			setup_completed_at = CASE WHEN $5 THEN NOW() ELSE setup_completed_at END,
			hotspot_dns_name = COALESCE(NULLIF($6, ''), hotspot_dns_name),
			provision_stage = CASE
				WHEN $5 AND stage_rank(provision_stage) < stage_rank('managed') THEN 'managed'
				ELSE provision_stage END,
			stage_detail = CASE
				WHEN $5 AND stage_rank(provision_stage) < stage_rank('managed') THEN ''
				ELSE stage_detail END,
			stage_updated_at = CASE
				WHEN $5 AND stage_rank(provision_stage) < stage_rank('managed') THEN NOW()
				ELSE stage_updated_at END,
			updated_at = NOW()
		WHERE id = $1
	`, routerID, string(payload), string(reportJSON), newSetupState, setupCompleted, req.Hotspot.DNSName)

	_, _ = s.pool.Exec(ctx, `
		INSERT INTO audit_logs (org_id, actor_user_id, actor_type, action, entity_type, entity_id, metadata)
		VALUES ($1,$2,'user','router.network_config.apply','router',$3,$4::jsonb)
	`, orgID, actor, routerID, fmt.Sprintf(`{"job_id":%q,"ports":%d,"status":%q}`, jobID.String(), len(req.Bridge.Ports), status))

	var fin *time.Time
	if t, ok := finishedAt.(time.Time); ok {
		fin = &t
	}
	return ConfigJob{
		ID: jobID, RouterID: routerID, Status: status,
		ResultReport: report, ErrorMessage: errMsg, ApplyRSC: rsc,
		ZeroTouch: &ZeroTouchBundle{
			Command:   zeroTouch,
			FetchOnly: FetchOnlyCommand(downloadURL, "syntropy-network.rsc", req.WANInterface, https),
			URL:       downloadURL, ExpiresAt: expires,
		},
		CreatedAt: now, FinishedAt: fin,
	}, nil
}

// GetConfigJob loads a job for the org.
func (s *Service) GetConfigJob(ctx context.Context, orgID, routerID, jobID uuid.UUID) (ConfigJob, error) {
	var j ConfigJob
	var reportRaw []byte
	var ztCmd, dlURL *string
	err := s.pool.QueryRow(ctx, `
		SELECT id, router_id, status, result_report, error_message, apply_rsc, zero_touch_cmd, download_url, created_at, finished_at
		FROM router_config_jobs
		WHERE id = $1 AND router_id = $2 AND org_id = $3
	`, jobID, routerID, orgID).Scan(
		&j.ID, &j.RouterID, &j.Status, &reportRaw, &j.ErrorMessage, &j.ApplyRSC, &ztCmd, &dlURL, &j.CreatedAt, &j.FinishedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return ConfigJob{}, ErrNotFound
	}
	if err != nil {
		return ConfigJob{}, err
	}
	j.ResultReport = decodeApplyReport(reportRaw)
	if ztCmd != nil && dlURL != nil {
		j.ZeroTouch = &ZeroTouchBundle{Command: *ztCmd, URL: *dlURL}
	}
	return j, nil
}

// FetchNetworkConfigRSC serves Phase-B script by path token (public).
func (s *Service) FetchNetworkConfigRSC(ctx context.Context, pathToken string) (body string, filename string, err error) {
	var (
		id      uuid.UUID
		rsc     string
		expires *time.Time
		portal  string
	)
	err = s.pool.QueryRow(ctx, `
		SELECT j.id, j.apply_rsc, j.expires_at, r.portal_slug
		FROM router_config_jobs j
		JOIN routers r ON r.id = j.router_id
		WHERE j.path_token = $1
	`, pathToken).Scan(&id, &rsc, &expires, &portal)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", ErrNotFound
	}
	if err != nil {
		return "", "", err
	}
	if expires != nil && time.Now().UTC().After(*expires) {
		return "", "", ErrNotFound
	}
	name := "syntropy-network.rsc"
	if portal != "" {
		name = "syntropy-" + portal + "-network.rsc"
	}
	return rsc, name, nil
}

func decodeApplyReport(raw []byte) []ApplyReportItem {
	if len(raw) == 0 {
		return nil
	}
	var items []ApplyReportItem
	if json.Unmarshal(raw, &items) != nil {
		return nil
	}
	return items
}

// isTunnelTimeout reports a hub-agent error that means the router stopped
// answering (tunnel or API session lost), not a RouterOS trap.
func isTunnelTimeout(msg string) bool {
	m := strings.ToLower(msg)
	for _, k := range []string{"i/o timeout", "connection reset", "broken pipe", "eof", "connection refused", "no route to host"} {
		if strings.Contains(m, k) {
			return true
		}
	}
	return false
}
