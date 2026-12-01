package fleet

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/auth"
)

// Stage2Spec is the operator-chosen layout captured when the paste is
// issued, so stage 2 is resumable without re-reading the UI form.
type Stage2Spec struct {
	WANInterface    string   `json:"wan_interface"`
	HotspotDNSName  string   `json:"hotspot_dns_name,omitempty"`
	HSGatewayCIDR   string   `json:"hs_gateway_cidr,omitempty"`
	HSPoolRanges    string   `json:"hs_pool_ranges,omitempty"`
	BridgePorts     []string `json:"bridge_ports,omitempty"`
	CompleteSiteKit bool     `json:"complete_site_kit,omitempty"`
	WifiEnabled     bool     `json:"wifi_enabled,omitempty"`
	WifiSSID        string   `json:"wifi_ssid,omitempty"`
	WifiIface       string   `json:"wifi_iface,omitempty"`
	WifiCountry     string   `json:"wifi_country,omitempty"`
	MgmtPort        string   `json:"mgmt_port,omitempty"`
	NasIdentifier   string   `json:"nas_identifier,omitempty"`
	PortalSlug      string   `json:"portal_slug,omitempty"`
	PortalHost      string   `json:"portal_host,omitempty"`
}

// Stage2Step is one idempotent, verified push over the management tunnel.
type Stage2Step struct {
	ID   string
	Name string
	Ops  []ConfigOp
}

// CoAIncomingPort is the UDP port this fleet's CoA sender uses first
// (services/api outbox and hub-agent default to 3799). Official RouterOS
// /radius incoming defaults to 1700; we pin 3799 so it matches the sender.
const CoAIncomingPort = "3799"

// Stage2Plan builds the additive stage-2 sequence. Customer Ethernet is only
// claimed when the operator opted into complete_site_kit or named ports —
// we never auto-enslave ether3–8. Factory 192.168.88.1 and admin/MAC-Winbox
// are left alone until the last, handshake-gated steps.
func Stage2Plan(spec Stage2Spec, tunnelIP, hubAddr, radiusHost string, radiusAuth, radiusAcct int, radiusSecret, edgeUser, macAuth, adminUser string) []Stage2Step {
	wan := sanitizeWANIface(spec.WANInterface)
	if wan == "" {
		wan = "ether1"
	}
	hsGW := spec.HSGatewayCIDR
	if hsGW == "" {
		hsGW = "10.10.0.1/24"
	}
	hsPool := spec.HSPoolRanges
	if hsPool == "" {
		hsPool = "10.10.0.10-10.10.0.250"
	}
	dnsName := strings.TrimSpace(spec.HotspotDNSName)
	if dnsName == "" {
		dnsName = DefaultHotspotDNSName
	}
	hsNet, hsGWIP := splitCIDR(hsGW)
	bridge := GuestVLANName
	if bridge == "" {
		bridge = "bridge-syntropy-hs"
	}
	ports := filterBridgePorts(spec.BridgePorts, wan)
	if spec.MgmtPort != "" {
		ports = filterBridgePorts(ports, spec.MgmtPort)
	}

	var steps []Stage2Step

	// 1. Detach named customer ports from the factory bridge before any add (C2).
	if len(ports) > 0 {
		var ops []ConfigOp
		for _, p := range ports {
			p = strings.TrimSpace(p)
			if p == "" || p == wan {
				continue
			}
			ops = append(ops, rmWhere("/interface/bridge/port", map[string]string{"interface": p}))
		}
		if len(ops) > 0 {
			steps = append(steps, Stage2Step{ID: "unbridge_ports", Name: "Detach customer ports from the factory bridge", Ops: ops})
		}
	}

	// 2. Guest bridge / address / DHCP — do not move 192.168.88.1 (C3).
	guestOps := []ConfigOp{
		addOp("/interface/bridge", map[string]string{"name": bridge, "comment": "syntropy-hs"}),
		addOp("/ip/address", map[string]string{"address": hsGW, "interface": bridge, "comment": "syntropy-hs-gw"}),
		addOp("/ip/pool", map[string]string{"name": "syntropy-hs-pool", "ranges": hsPool}),
		addOp("/ip/dhcp-server/network", map[string]string{"address": hsNet, "gateway": hsGWIP, "comment": "syntropy-hs"}),
		addOp("/ip/dhcp-server", map[string]string{"name": "syntropy-hs", "interface": bridge, "address-pool": "syntropy-hs-pool", "comment": "syntropy-hs"}),
	}
	for _, p := range ports {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		guestOps = append(guestOps, addOp("/interface/bridge/port", map[string]string{"bridge": bridge, "interface": p, "comment": "syntropy-hs-port"}))
	}
	steps = append(steps, Stage2Step{ID: "guest_plane", Name: "Guest bridge, gateway, and DHCP", Ops: guestOps})

	// 3. RADIUS + incoming CoA on the port the server actually sends (3799).
	radiusOps := []ConfigOp{
		rmWhere("/radius", map[string]string{"comment": "syntropy-radius"}),
		addOp("/radius", map[string]string{
			"service": "hotspot,ppp", "address": radiusHost, "secret": radiusSecret,
			"authentication-port": fmt.Sprintf("%d", radiusAuth),
			"accounting-port":     fmt.Sprintf("%d", radiusAcct),
			"timeout":             "3s", "comment": "syntropy-radius",
		}),
		setOp("/radius/incoming", nil, map[string]string{"accept": "yes", "port": CoAIncomingPort}),
	}
	if tunnelIP != "" && radiusHost != "" {
		radiusOps[1].Params["src-address"] = strings.Split(tunnelIP, "/")[0]
	}
	if hubAddr != "" && radiusSecret != "" {
		radiusOps = append(radiusOps,
			rmWhere("/radius", map[string]string{"comment": "syntropy-coa-source"}),
			addOp("/radius", map[string]string{"service": "login", "address": hubAddr, "secret": radiusSecret, "timeout": "1s", "comment": "syntropy-coa-source"}),
		)
	}
	steps = append(steps, Stage2Step{ID: "radius", Name: "RADIUS client and incoming CoA on UDP " + CoAIncomingPort, Ops: radiusOps})

	// 4. Hotspot profile + server (additive; no factory LAN change).
	hsOps := []ConfigOp{
		rmWhere("/ip/hotspot/profile", map[string]string{"name": "syntropy-profile"}),
		addOp("/ip/hotspot/profile", map[string]string{
			"name": "syntropy-profile", "use-radius": "yes", "nas-port-type": "wireless-802.11",
			"radius-accounting": "yes", "radius-interim-update": "1m",
			"login-by": "http-pap,cookie", "html-directory": "hotspot",
			"hotspot-address": hsGWIP, "dns-name": dnsName,
		}),
		rmWhere("/ip/hotspot", map[string]string{"name": "hs-syntropy"}),
		addOp("/ip/hotspot", map[string]string{"name": "hs-syntropy", "interface": bridge, "address-pool": "syntropy-hs-pool", "profile": "syntropy-profile"}),
	}
	if macAuth != "" {
		hsOps = append(hsOps, setOp("/ip/hotspot/profile", map[string]string{"name": "syntropy-profile"}, map[string]string{"mac-auth-password": macAuth, "login-by": "http-pap,mac,cookie,mac-cookie"}))
	}
	if dnsName != "" {
		hsOps = append(hsOps,
			rmWhere("/ip/dns/static", map[string]string{"name": dnsName}),
			addOp("/ip/dns/static", map[string]string{"name": dnsName, "address": hsGWIP, "comment": "syntropy-hotspot-dns"}),
		)
	}
	steps = append(steps, Stage2Step{ID: "hotspot", Name: "Hotspot profile and server", Ops: hsOps})

	// 5. Additive firewall: masquerade WAN, CoA accept, guest forward basics.
	// Do not remove defconf filter rules (H1 / "don't wipe blindly").
	fw := []ConfigOp{
		addOp("/ip/firewall/nat", map[string]string{"chain": "srcnat", "action": "masquerade", "out-interface": wan, "comment": "syntropy-nat"}),
		addOp("/ip/firewall/filter", map[string]string{"chain": "forward", "action": "accept", "connection-state": "established,related,untracked", "comment": "syntropy-fwd-est"}),
		addOp("/ip/firewall/filter", map[string]string{"chain": "forward", "action": "accept", "in-interface": bridge, "comment": "syntropy-fwd-guest"}),
	}
	if hubAddr != "" {
		fw = append(fw, addOp("/ip/firewall/filter", map[string]string{
			"chain": "input", "action": "accept", "protocol": "udp", "dst-port": CoAIncomingPort,
			"in-interface": "wg-syntropy", "src-address": hubAddr, "comment": "syntropy-coa-in",
		}))
	} else {
		fw = append(fw, addOp("/ip/firewall/filter", map[string]string{
			"chain": "input", "action": "accept", "protocol": "udp", "dst-port": CoAIncomingPort,
			"in-interface": "wg-syntropy", "comment": "syntropy-coa-in",
		}))
	}
	steps = append(steps, Stage2Step{ID: "firewall", Name: "Additive NAT and filter rules (defconf kept)", Ops: fw})

	// 6. Service hardening — not MAC-Winbox / discovery (those wait until last).
	steps = append(steps, Stage2Step{ID: "services", Name: "Disable telnet, ftp, and www", Ops: []ConfigOp{
		setOp("/ip/service", map[string]string{"name": "telnet"}, map[string]string{"disabled": "yes"}),
		setOp("/ip/service", map[string]string{"name": "ftp"}, map[string]string{"disabled": "yes"}),
		setOp("/ip/service", map[string]string{"name": "www"}, map[string]string{"disabled": "yes"}),
		setOp("/ip/ssh", nil, map[string]string{"strong-crypto": "yes"}),
	}})

	// 7. After a verified tunnel (this plan only runs when Connected), scope
	// MAC-Winbox / discovery to the MGMT list that already includes the WG
	// interface. Factory admin is NOT disabled here (C4 / H1).
	steps = append(steps, Stage2Step{ID: "mgmt_scope", Name: "Scope MAC-Winbox and discovery to MGMT (tunnel proven)", Ops: []ConfigOp{
		addOp("/interface/list", map[string]string{"name": "MGMT", "comment": "syntropy-mgmt-list"}),
		addOp("/interface/list/member", map[string]string{"list": "MGMT", "interface": "wg-syntropy", "comment": "syntropy-mgmt-wg"}),
		setOp("/tool/mac-server", nil, map[string]string{"allowed-interface-list": "MGMT"}),
		setOp("/tool/mac-server/mac-winbox", nil, map[string]string{"allowed-interface-list": "MGMT"}),
		setOp("/ip/neighbor/discovery-settings", nil, map[string]string{"discover-interface-list": "MGMT"}),
	}})

	_ = edgeUser
	_ = adminUser
	_ = hsNet
	return steps
}

// ApplyStage2 runs remaining Stage2Plan steps over the tunnel, persisting a
// cursor so a retry resumes. Call only after a live handshake (Connected).
func (s *Service) ApplyStage2(ctx context.Context, orgID, routerID uuid.UUID) error {
	if bootstrapFrozen(routerID) {
		return ErrBootstrapFrozen
	}
	r, err := s.GetRouter(ctx, orgID, routerID)
	if err != nil {
		return err
	}
	var (
		status string
		cursor int
		raw    []byte
		tun    *string
	)
	err = s.pool.QueryRow(ctx, `
		SELECT COALESCE(provision_status, ''), stage2_cursor, stage2_spec, wg_allowed_ip::text
		FROM routers WHERE id = $1 AND org_id = $2
	`, routerID, orgID).Scan(&status, &cursor, &raw, &tun)
	if err != nil {
		return err
	}
	if status == ProvisionStatusReady {
		return nil
	}
	if status != ProvisionStatusConnected && status != ProvisionStatusConfiguring && status != ProvisionStatusFailed {
		return fmt.Errorf("%w: stage 2 requires connected status, have %q", ErrInvalidInput, status)
	}
	var spec Stage2Spec
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &spec)
	}
	if spec.WANInterface == "" {
		spec.WANInterface = r.WANInterface
	}
	if spec.NasIdentifier == "" {
		spec.NasIdentifier = r.NasIdentifier
	}
	if spec.PortalSlug == "" {
		spec.PortalSlug = r.PortalSlug
	}
	if spec.HotspotDNSName == "" && r.HotspotDNSName != nil {
		spec.HotspotDNSName = *r.HotspotDNSName
	}

	tunnelIP := ""
	if tun != nil {
		tunnelIP = *tun
	}
	nc, nerr := s.enrollNetContext(ctx, orgID)
	if nerr != nil {
		return nerr
	}
	radiusHost, authPort, acctPort := enrollRadiusTarget(s.hubWGAddress(), nc.radiusHost, nc.radiusAuthPort, nc.radiusAcctPort)
	edgeUser, _, _ := s.EnsureROSAPICredentials(ctx, routerID)
	macAuth, _ := s.EnsureMACAuthPassword(ctx, orgID, routerID)
	adminUser, _, _ := s.existingRouterAdmin(ctx, orgID, routerID)

	steps := Stage2Plan(spec, tunnelIP, s.hubWGAddress(), radiusHost, authPort, acctPort, nc.orgSecret, edgeUser, macAuth, adminUser)
	if _, err := s.pool.Exec(ctx, `
		UPDATE routers SET provision_status = $2, stage_detail = $3, stage_updated_at = NOW(), updated_at = NOW()
		WHERE id = $1
	`, routerID, ProvisionStatusConfiguring, "starting stage 2"); err != nil {
		return err
	}

	for i, step := range steps {
		if cursor > i {
			continue
		}
		if len(step.Ops) == 0 {
			cursor = i + 1
			continue
		}
		out, perr := s.PushRouterOps(ctx, orgID, routerID, auth.RoleOwner, step.Ops)
		if perr != nil {
			return s.failStage2(ctx, routerID, step, perr.Error())
		}
		if !out.Applied {
			reason := out.Reason
			if reason == "" {
				reason = "not applied"
			}
			return s.failStage2(ctx, routerID, step, reason)
		}
		cursor = i + 1
		if _, err := s.pool.Exec(ctx, `
			UPDATE routers SET stage2_cursor = $2, stage_detail = $3, stage_updated_at = NOW(), updated_at = NOW()
			WHERE id = $1
		`, routerID, cursor, "completed "+step.ID); err != nil {
			return err
		}
		slog.Info("stage2 step applied", "router_id", routerID, "step", step.ID, "component", "fleet")
	}

	// Telemetry over the tunnel (same as the legacy auto-hardening chain).
	if telOps, terr := s.MetricsEnableOps(ctx, routerID); terr != nil {
		slog.Warn("stage2 telemetry ops unavailable", "error", terr, "component", "fleet")
	} else if tout, terr := s.PushRouterOps(ctx, orgID, routerID, auth.RoleOwner, telOps); terr != nil || !tout.Applied {
		slog.Warn("stage2 telemetry deferred", "error", terr, "reason", tout.Reason, "component", "fleet")
	}

	// Factory admin disable only after the named admin can log in (C4).
	if disable, derr := s.PushGuardedAdminDisable(ctx, orgID, routerID); derr == nil && !disable.Applied {
		slog.Warn("stage2 admin disable deferred", "reason", disable.Reason, "component", "fleet")
	}

	_, err = s.pool.Exec(ctx, `
		UPDATE routers SET provision_status = $2, stage2_cursor = $3,
			provision_stage = CASE
				WHEN stage_rank(provision_stage) < stage_rank('hardened') THEN 'hardened'
				ELSE provision_stage END,
			stage_detail = 'stage 2 complete',
			stage_updated_at = NOW(), hardening_pushed_at = COALESCE(hardening_pushed_at, NOW()),
			updated_at = NOW()
		WHERE id = $1
	`, routerID, ProvisionStatusReady, cursor)
	return err
}

func (s *Service) failStage2(ctx context.Context, routerID uuid.UUID, step Stage2Step, reason string) error {
	detail := "stage 2 failed at " + step.ID + ": " + reason
	if len(detail) > 400 {
		detail = detail[:400]
	}
	_, _ = s.pool.Exec(ctx, `
		UPDATE routers SET provision_status = $2, stage_detail = $3, stage_updated_at = NOW(), updated_at = NOW()
		WHERE id = $1
	`, routerID, ProvisionStatusFailed, detail)
	return fmt.Errorf("%s", detail)
}

// MarkStage1Connected records a proven WireGuard handshake and queues stage 2.
func (s *Service) MarkStage1Connected(ctx context.Context, orgID, routerID uuid.UUID) error {
	if bootstrapFrozen(routerID) {
		return ErrBootstrapFrozen
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE routers SET provision_status = $3,
			stage_detail = 'wireguard handshake confirmed',
			stage_updated_at = NOW(), updated_at = NOW()
		WHERE id = $1 AND org_id = $2
		  AND provision_status IN ($4, $5)
	`, routerID, orgID, ProvisionStatusConnected, ProvisionStatusPendingPaste, ProvisionStatusFailed)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		// Already connected/configuring/ready — still ensure a stage-2 event exists.
	}
	// Cast $2 explicitly to uuid everywhere. A bare $2::text (for the
	// payload) makes Postgres infer the parameter as text, then
	// `aggregate_id = $2` fails with "operator does not exist: uuid = text".
	_, err = s.pool.Exec(ctx, `
		INSERT INTO outbox (org_id, aggregate_type, aggregate_id, event_type, payload)
		SELECT $1, 'router', $2::uuid, 'router_stage2', jsonb_build_object('router_id', ($2::uuid)::text)
		WHERE NOT EXISTS (
			SELECT 1 FROM outbox o
			WHERE o.event_type = 'router_stage2' AND o.aggregate_id = $2::uuid
			  AND o.status IN ('pending', 'processing')
		)
		AND EXISTS (
			SELECT 1 FROM routers r
			WHERE r.id = $2::uuid AND r.provision_status IN ($3, $4)
		)
	`, orgID, routerID, ProvisionStatusConnected, ProvisionStatusConfiguring)
	return err
}

// queueStagedConnected promotes pending_paste routers that already have a
// fresh handshake (worker path). The confirm endpoint does the same when the
// router polls, so either side can win the race; MarkStage1Connected is
// idempotent.
func (s *Service) queueStagedConnected(ctx context.Context) {
	if s.pool == nil {
		return
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, org_id FROM routers
		WHERE provision_status = $1
		  AND status = 'online'
		  AND last_handshake_at IS NOT NULL
		  AND last_handshake_at > NOW() - INTERVAL '3 minutes'
	`, ProvisionStatusPendingPaste)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var id, org uuid.UUID
		if err := rows.Scan(&id, &org); err != nil {
			continue
		}
		if err := s.MarkStage1Connected(ctx, org, id); err != nil {
			slog.Warn("stage1 connect queue", "router", id, "error", err, "component", "fleet")
		}
	}
}
