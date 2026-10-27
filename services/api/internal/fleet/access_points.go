package fleet

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/radiuswriter"
)

// Guest and access-point VLANs. One management VLAN for every access point
// on the router; the static lease identifies which one. VLAN 1 is unused.
const (
	HotspotBridge = "bridge-syntropy-hs"
	GuestVLANID   = 100
	GuestVLANName = "vlan-syntropy-hs"
	APVLANID      = 88
	APVLANName    = "vlan-syntropy-ap"
	APGatewayCIDR = "10.88.0.1/24"
	APSubnet      = "10.88.0.0/24"
	APGatewayIP   = "10.88.0.1"
	APDHCPServer  = "ap-dhcp"
	APLeaseFirst  = 10
	APLeaseLast   = 250
)

// AccessPoint is a bridged radio. Its own traffic is tagged with the
// management VLAN and receives a static DHCP lease. Phones on its SSID stay
// untagged on the guest VLAN and keep the captive portal.
type AccessPoint struct {
	ID              uuid.UUID  `json:"id"`
	Name            string     `json:"name"`
	MACAddress      string     `json:"mac_address"`
	UplinkPort      string     `json:"uplink_port"`
	Address         string     `json:"address,omitempty"`
	VLANID          int        `json:"vlan_id"`
	AppliedAt       *time.Time `json:"applied_at,omitempty"`
	Applied         bool       `json:"applied"`
	LeaseAppliedAt  *time.Time `json:"lease_applied_at,omitempty"`
	BypassClearedAt *time.Time `json:"bypass_cleared_at,omitempty"`
	LeaseApplied    bool       `json:"lease_applied"`
	BypassPresent   bool       `json:"bypass_present"`
	CreatedAt       time.Time  `json:"created_at"`
}

// AddAccessPointRequest is the router-management form.
type AddAccessPointRequest struct {
	Name       string `json:"name"`
	MACAddress string `json:"mac_address"`
	UplinkPort string `json:"uplink_port"`
}

func accessPointComment(id uuid.UUID) string {
	return "syntropy-ap-" + strings.ReplaceAll(id.String(), "-", "")
}

func (ap AccessPoint) bypassPresent() bool {
	return ap.AppliedAt != nil && ap.BypassClearedAt == nil
}

func decorateAccessPoint(ap *AccessPoint) {
	ap.VLANID = APVLANID
	ap.Applied = ap.AppliedAt != nil
	ap.LeaseApplied = ap.LeaseAppliedAt != nil
	ap.BypassPresent = ap.bypassPresent()
}

// nextAPAddress returns the lowest free host in 10.88.0.10–10.88.0.250.
func nextAPAddress(used []netip.Addr) (netip.Addr, error) {
	taken := make(map[netip.Addr]bool, len(used))
	for _, addr := range used {
		taken[addr] = true
	}
	for host := APLeaseFirst; host <= APLeaseLast; host++ {
		addr := netip.AddrFrom4([4]byte{10, 88, 0, byte(host)})
		if !taken[addr] {
			return addr, nil
		}
	}
	return netip.Addr{}, fmt.Errorf("%w: no management addresses left on this router", ErrConflict)
}

func validateUplinkPort(port, wan string) (string, error) {
	port = strings.TrimSpace(port)
	wan = strings.TrimSpace(wan)
	if wan == "" {
		wan = "ether1"
	}
	if port == "" || port == wan {
		return "", fmt.Errorf("%w: uplink_port is required and must not be the WAN port", ErrInvalidInput)
	}
	if strings.ContainsAny(port, " \t\n\";\\") {
		return "", fmt.Errorf("%w: uplink_port is not a valid interface name", ErrInvalidInput)
	}
	lower := strings.ToLower(port)
	switch {
	case lower == "lo",
		strings.HasPrefix(lower, "bridge"),
		strings.HasPrefix(lower, "wg"),
		strings.HasPrefix(lower, "vlan"),
		strings.HasPrefix(lower, "gre"),
		strings.HasPrefix(lower, "ovpn"),
		strings.HasPrefix(lower, "wifi"),
		strings.HasPrefix(lower, "wlan"):
		return "", fmt.Errorf("%w: uplink_port must be the Ethernet port the access point is plugged into", ErrInvalidInput)
	}
	return port, nil
}

// uplinkMatchesDesiredPorts rejects an uplink that is not one of the bridge
// ports already chosen for this router. An empty desired config skips the check.
func uplinkMatchesDesiredPorts(port string, raw json.RawMessage) error {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var cfg struct {
		Bridge struct {
			Ports []string `json:"ports"`
		} `json:"bridge"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil || len(cfg.Bridge.Ports) == 0 {
		return nil
	}
	for _, candidate := range cfg.Bridge.Ports {
		if strings.TrimSpace(candidate) == port {
			return nil
		}
	}
	return fmt.Errorf("%w: uplink_port must be one of the hotspot bridge ports", ErrInvalidInput)
}

func distinctPorts(ports []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, p := range ports {
		p = strings.TrimSpace(p)
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

func optionalAdd(menu string, params map[string]string) ConfigOp {
	op := addOp(menu, params)
	op.Optional = true
	return op
}

// ensureManagementPlaneOps creates the management VLAN interface and the
// static-only DHCP server. Repeated pushes converge.
func ensureManagementPlaneOps() []ConfigOp {
	return []ConfigOp{
		addOp("/interface/vlan", map[string]string{
			"name": APVLANName, "interface": HotspotBridge, "vlan-id": fmt.Sprint(APVLANID),
			"arp": "reply-only", "comment": "syntropy-ap-vlan",
		}),
		setOp("/interface/vlan", map[string]string{"name": APVLANName}, map[string]string{
			"interface": HotspotBridge, "vlan-id": fmt.Sprint(APVLANID), "arp": "reply-only",
		}),
		rmWhere("/ip/address", map[string]string{"comment": "syntropy-ap-gateway"}),
		addOp("/ip/address", map[string]string{
			"address": APGatewayCIDR, "interface": APVLANName, "comment": "syntropy-ap-gateway",
		}),
		rmWhere("/ip/dhcp-server", map[string]string{"name": APDHCPServer}),
		addOp("/ip/dhcp-server", map[string]string{
			"name": APDHCPServer, "interface": APVLANName, "address-pool": "static-only",
			"disabled": "no", "lease-time": "1d", "authoritative": "yes", "add-arp": "yes",
			"comment": "syntropy-ap",
		}),
		rmWhere("/ip/dhcp-server/network", map[string]string{"comment": "syntropy-ap"}),
		addOp("/ip/dhcp-server/network", map[string]string{
			"address": APSubnet, "gateway": APGatewayIP, "dns-server": APGatewayIP, "comment": "syntropy-ap",
		}),
	}
}

// bridgeVLANOps rewrites the two Syntropy bridge VLAN rows from the full
// port sets. VLAN 100 carries every customer port untagged. VLAN 88 is
// tagged toward the bridge CPU and each access-point uplink.
func bridgeVLANOps(customerPorts, uplinks []string) []ConfigOp {
	untagged := strings.Join(distinctPorts(customerPorts), ",")
	tagged := append([]string{HotspotBridge}, distinctPorts(uplinks)...)
	guest := map[string]string{
		"bridge": HotspotBridge, "vlan-ids": fmt.Sprint(GuestVLANID),
		"tagged": HotspotBridge, "comment": "syntropy-vlan-100",
	}
	if untagged != "" {
		guest["untagged"] = untagged
	}
	return []ConfigOp{
		rmWhere("/interface/bridge/vlan", map[string]string{"comment": "syntropy-vlan-100"}),
		addOp("/interface/bridge/vlan", guest),
		rmWhere("/interface/bridge/vlan", map[string]string{"comment": "syntropy-vlan-88"}),
		addOp("/interface/bridge/vlan", map[string]string{
			"bridge": HotspotBridge, "vlan-ids": fmt.Sprint(APVLANID),
			"tagged": strings.Join(tagged, ","), "comment": "syntropy-vlan-88",
		}),
	}
}

func hybridPortOps(port string) []ConfigOp {
	add := optionalAdd("/interface/bridge/port", map[string]string{
		"bridge": HotspotBridge, "interface": port, "pvid": fmt.Sprint(GuestVLANID),
		"frame-types": "admit-all", "ingress-filtering": "yes", "comment": "syntropy-ap-port",
	})
	return []ConfigOp{
		add,
		setOp("/interface/bridge/port", map[string]string{"interface": port}, map[string]string{
			"pvid": fmt.Sprint(GuestVLANID), "frame-types": "admit-all",
			"ingress-filtering": "yes", "comment": "syntropy-ap-port",
		}),
	}
}

func accessPortOps(port string) []ConfigOp {
	return []ConfigOp{
		setOp("/interface/bridge/port", map[string]string{"interface": port}, map[string]string{
			"pvid": fmt.Sprint(GuestVLANID), "frame-types": "admit-only-untagged-and-priority-tagged",
			"ingress-filtering": "yes", "comment": "syntropy-hs-port",
		}),
	}
}

func leaseOps(ap AccessPoint) []ConfigOp {
	comment := accessPointComment(ap.ID)
	return []ConfigOp{
		rmWhere("/ip/dhcp-server/lease", map[string]string{"comment": comment}),
		addOp("/ip/dhcp-server/lease", map[string]string{
			"address": ap.Address, "mac-address": ap.MACAddress,
			"server": APDHCPServer, "comment": comment,
		}),
	}
}

// AccessPointInstallOps pushes the management VLAN, trunk port, and static
// lease for every access point in the set. It does not add a hotspot bypass.
func AccessPointInstallOps(aps []AccessPoint) []ConfigOp {
	var uplinks []string
	for _, ap := range aps {
		uplinks = append(uplinks, ap.UplinkPort)
	}
	ops := ensureManagementPlaneOps()
	// VLAN 100 membership is owned by bootstrap and network-config, which
	// know every customer port. This push only rewrites VLAN 88.
	tagged := append([]string{HotspotBridge}, distinctPorts(uplinks)...)
	ops = append(ops,
		rmWhere("/interface/bridge/vlan", map[string]string{"comment": "syntropy-vlan-88"}),
		addOp("/interface/bridge/vlan", map[string]string{
			"bridge": HotspotBridge, "vlan-ids": fmt.Sprint(APVLANID),
			"tagged": strings.Join(tagged, ","), "comment": "syntropy-vlan-88",
		}),
	)
	seen := map[string]bool{}
	for _, ap := range aps {
		if ap.UplinkPort == "" || seen[ap.UplinkPort] {
			continue
		}
		seen[ap.UplinkPort] = true
		ops = append(ops, hybridPortOps(ap.UplinkPort)...)
	}
	for _, ap := range aps {
		if ap.Address == "" || ap.MACAddress == "" {
			continue
		}
		ops = append(ops, leaseOps(ap)...)
	}
	return ops
}

// AccessPointClearOps removes one access point from the management VLAN and
// restores its port to a guest access port when no other access point uses it.
// Any leftover hotspot bypass for that MAC is removed with it.
func AccessPointClearOps(removed AccessPoint, remaining []AccessPoint) []ConfigOp {
	ops := []ConfigOp{
		rmWhere("/ip/dhcp-server/lease", map[string]string{"comment": accessPointComment(removed.ID)}),
		rmWhere("/ip/hotspot/ip-binding", map[string]string{"comment": accessPointComment(removed.ID)}),
	}
	if removed.MACAddress != "" {
		ops = append(ops, rmWhere("/ip/hotspot/ip-binding", map[string]string{"mac-address": removed.MACAddress}))
	}
	stillUsed := false
	var uplinks []string
	for _, ap := range remaining {
		uplinks = append(uplinks, ap.UplinkPort)
		if ap.UplinkPort == removed.UplinkPort {
			stillUsed = true
		}
	}
	tagged := append([]string{HotspotBridge}, distinctPorts(uplinks)...)
	ops = append(ops,
		rmWhere("/interface/bridge/vlan", map[string]string{"comment": "syntropy-vlan-88"}),
		addOp("/interface/bridge/vlan", map[string]string{
			"bridge": HotspotBridge, "vlan-ids": fmt.Sprint(APVLANID),
			"tagged": strings.Join(tagged, ","), "comment": "syntropy-vlan-88",
		}),
	)
	if removed.UplinkPort != "" && !stillUsed {
		ops = append(ops, accessPortOps(removed.UplinkPort)...)
	}
	return ops
}

// ClearAccessPointBypassOps removes a legacy hotspot bypass and does not add one.
func ClearAccessPointBypassOps(id uuid.UUID, mac string) []ConfigOp {
	ops := []ConfigOp{
		rmWhere("/ip/hotspot/ip-binding", map[string]string{"comment": accessPointComment(id)}),
	}
	if mac != "" {
		ops = append(ops, rmWhere("/ip/hotspot/ip-binding", map[string]string{"mac-address": mac}))
	}
	return ops
}

func (s *Service) ListAccessPoints(ctx context.Context, orgID, routerID uuid.UUID) ([]AccessPoint, error) {
	if _, err := s.GetRouter(ctx, orgID, routerID); err != nil {
		return nil, err
	}
	return s.listAccessPoints(ctx, s.pool, orgID, routerID)
}

type accessQueryer interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func (s *Service) listAccessPoints(ctx context.Context, q accessQueryer, orgID, routerID uuid.UUID) ([]AccessPoint, error) {
	rows, err := q.Query(ctx, `
		SELECT id, name, mac_address, uplink_port, host(address), applied_at, lease_applied_at, bypass_cleared_at, created_at
		FROM router_access_points
		WHERE org_id = $1 AND router_id = $2
		ORDER BY created_at ASC
	`, orgID, routerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AccessPoint
	for rows.Next() {
		var ap AccessPoint
		var address *string
		if err := rows.Scan(&ap.ID, &ap.Name, &ap.MACAddress, &ap.UplinkPort, &address, &ap.AppliedAt, &ap.LeaseAppliedAt, &ap.BypassClearedAt, &ap.CreatedAt); err != nil {
			return nil, err
		}
		if address != nil {
			ap.Address = *address
		}
		decorateAccessPoint(&ap)
		out = append(out, ap)
	}
	if out == nil {
		out = []AccessPoint{}
	}
	return out, rows.Err()
}

func (s *Service) listAccessPointUplinks(ctx context.Context, orgID, routerID uuid.UUID) ([]string, error) {
	aps, err := s.listAccessPoints(ctx, s.pool, orgID, routerID)
	if err != nil {
		return nil, err
	}
	var ports []string
	for _, ap := range aps {
		ports = append(ports, ap.UplinkPort)
	}
	return distinctPorts(ports), nil
}

// AddAccessPoint records the AP, reserves a management address, and pushes
// the VLAN trunk and static lease when the tunnel is up.
func (s *Service) AddAccessPoint(ctx context.Context, orgID, routerID uuid.UUID, role auth.Role, req AddAccessPointRequest) (AccessPoint, PushOutcome, error) {
	if !auth.CanWriteOrg(role) {
		return AccessPoint{}, PushOutcome{}, ErrForbidden
	}
	name, err := validateAccessPointName(req.Name)
	if err != nil {
		return AccessPoint{}, PushOutcome{}, err
	}
	router, err := s.GetRouter(ctx, orgID, routerID)
	if err != nil {
		return AccessPoint{}, PushOutcome{}, err
	}
	port, err := validateUplinkPort(req.UplinkPort, router.WANInterface)
	if err != nil {
		return AccessPoint{}, PushOutcome{}, err
	}
	if err := uplinkMatchesDesiredPorts(port, router.DesiredNetworkConfig); err != nil {
		return AccessPoint{}, PushOutcome{}, err
	}
	mac := radiuswriter.NormalizeMAC(req.MACAddress)
	if mac == "" {
		return AccessPoint{}, PushOutcome{}, fmt.Errorf("%w: mac_address must be 6 octets", ErrInvalidInput)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return AccessPoint{}, PushOutcome{}, err
	}
	defer tx.Rollback(ctx)

	var existing uuid.UUID
	err = tx.QueryRow(ctx, `
		SELECT id FROM router_access_points WHERE router_id = $1 AND mac_address = $2
	`, routerID, mac).Scan(&existing)
	if err == nil {
		return AccessPoint{}, PushOutcome{}, fmt.Errorf("%w: this access point is already on the router", ErrConflict)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return AccessPoint{}, PushOutcome{}, err
	}

	usedRows, err := tx.Query(ctx, `
		SELECT host(address) FROM router_access_points
		WHERE router_id = $1 AND address IS NOT NULL
		FOR UPDATE
	`, routerID)
	if err != nil {
		return AccessPoint{}, PushOutcome{}, err
	}
	var used []netip.Addr
	for usedRows.Next() {
		var raw string
		if err := usedRows.Scan(&raw); err != nil {
			usedRows.Close()
			return AccessPoint{}, PushOutcome{}, err
		}
		addr, err := netip.ParseAddr(raw)
		if err != nil {
			usedRows.Close()
			return AccessPoint{}, PushOutcome{}, err
		}
		used = append(used, addr)
	}
	usedRows.Close()
	if err := usedRows.Err(); err != nil {
		return AccessPoint{}, PushOutcome{}, err
	}
	addr, err := nextAPAddress(used)
	if err != nil {
		return AccessPoint{}, PushOutcome{}, err
	}

	ap := AccessPoint{
		ID: uuid.New(), Name: name, MACAddress: mac, UplinkPort: port,
		Address: addr.String(), CreatedAt: time.Now().UTC(),
	}
	decorateAccessPoint(&ap)
	_, err = tx.Exec(ctx, `
		INSERT INTO router_access_points (id, org_id, router_id, name, mac_address, uplink_port, address, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7::inet, $8)
	`, ap.ID, orgID, routerID, ap.Name, ap.MACAddress, ap.UplinkPort, ap.Address, ap.CreatedAt)
	if err != nil {
		if strings.Contains(err.Error(), "unique") || strings.Contains(err.Error(), "duplicate") {
			return AccessPoint{}, PushOutcome{}, fmt.Errorf("%w: this access point is already on the router", ErrConflict)
		}
		return AccessPoint{}, PushOutcome{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return AccessPoint{}, PushOutcome{}, err
	}

	all, err := s.listAccessPoints(ctx, s.pool, orgID, routerID)
	if err != nil {
		return ap, PushOutcome{}, err
	}
	push, err := s.PushRouterOps(ctx, orgID, routerID, role, AccessPointInstallOps(all))
	if err != nil {
		return ap, PushOutcome{}, err
	}
	if push.Applied {
		now := time.Now().UTC()
		_, _ = s.pool.Exec(ctx, `UPDATE router_access_points SET lease_applied_at = $2 WHERE id = $1`, ap.ID, now)
		ap.LeaseAppliedAt = &now
		ap.LeaseApplied = true
	}
	return ap, push, nil
}

// InstallAccessPoint pushes the management VLAN and static lease again.
func (s *Service) InstallAccessPoint(ctx context.Context, orgID, routerID, apID uuid.UUID, role auth.Role) (AccessPoint, PushOutcome, error) {
	if !auth.CanWriteOrg(role) {
		return AccessPoint{}, PushOutcome{}, ErrForbidden
	}
	if _, err := s.getAccessPoint(ctx, orgID, routerID, apID); err != nil {
		return AccessPoint{}, PushOutcome{}, err
	}
	all, err := s.listAccessPoints(ctx, s.pool, orgID, routerID)
	if err != nil {
		return AccessPoint{}, PushOutcome{}, err
	}
	push, err := s.PushRouterOps(ctx, orgID, routerID, role, AccessPointInstallOps(all))
	if err != nil {
		return AccessPoint{}, PushOutcome{}, err
	}
	var ap AccessPoint
	for _, item := range all {
		if item.ID == apID {
			ap = item
			break
		}
	}
	if push.Applied {
		now := time.Now().UTC()
		_, _ = s.pool.Exec(ctx, `UPDATE router_access_points SET lease_applied_at = $2 WHERE id = $1`, ap.ID, now)
		ap.LeaseAppliedAt = &now
		ap.LeaseApplied = true
	}
	return ap, push, nil
}

// ClearAccessPointBypass removes a legacy hotspot bypass after the management
// lease is on the router. It refuses while the access point would fall back
// onto the captive portal.
func (s *Service) ClearAccessPointBypass(ctx context.Context, orgID, routerID, apID uuid.UUID, role auth.Role) (AccessPoint, PushOutcome, error) {
	if !auth.CanWriteOrg(role) {
		return AccessPoint{}, PushOutcome{}, ErrForbidden
	}
	ap, err := s.getAccessPoint(ctx, orgID, routerID, apID)
	if err != nil {
		return AccessPoint{}, PushOutcome{}, err
	}
	if ap.LeaseAppliedAt == nil {
		return AccessPoint{}, PushOutcome{}, fmt.Errorf("%w: install the management lease before removing the old bypass", ErrConflict)
	}
	push, err := s.PushRouterOps(ctx, orgID, routerID, role, ClearAccessPointBypassOps(ap.ID, ap.MACAddress))
	if err != nil {
		return ap, PushOutcome{}, err
	}
	if push.Applied {
		now := time.Now().UTC()
		_, _ = s.pool.Exec(ctx, `UPDATE router_access_points SET bypass_cleared_at = $2 WHERE id = $1`, ap.ID, now)
		ap.BypassClearedAt = &now
		ap.BypassPresent = false
	}
	return ap, push, nil
}

// RemoveAccessPoint clears the lease and trunk membership, then forgets the AP.
// An access point whose router config is still installed is kept when the
// tunnel cannot take it off.
func (s *Service) RemoveAccessPoint(ctx context.Context, orgID, routerID, apID uuid.UUID, role auth.Role) (PushOutcome, error) {
	if !auth.CanWriteOrg(role) {
		return PushOutcome{}, ErrForbidden
	}
	ap, err := s.getAccessPoint(ctx, orgID, routerID, apID)
	if err != nil {
		return PushOutcome{}, err
	}
	var push PushOutcome
	if ap.LeaseAppliedAt != nil || ap.bypassPresent() {
		all, err := s.listAccessPoints(ctx, s.pool, orgID, routerID)
		if err != nil {
			return PushOutcome{}, err
		}
		var remaining []AccessPoint
		for _, item := range all {
			if item.ID != ap.ID {
				remaining = append(remaining, item)
			}
		}
		push, err = s.PushRouterOps(ctx, orgID, routerID, role, AccessPointClearOps(ap, remaining))
		if err != nil {
			return PushOutcome{}, err
		}
		if !push.Applied {
			if push.Reason == "" {
				push.Reason = "router offline or management tunnel unavailable"
			}
			return push, fmt.Errorf("%w: access point config is still on the router (%s)", ErrConflict, push.Reason)
		}
	}
	_, err = s.pool.Exec(ctx, `DELETE FROM router_access_points WHERE id = $1 AND org_id = $2`, ap.ID, orgID)
	return push, err
}

func (s *Service) getAccessPoint(ctx context.Context, orgID, routerID, apID uuid.UUID) (AccessPoint, error) {
	var ap AccessPoint
	var address *string
	err := s.pool.QueryRow(ctx, `
		SELECT id, name, mac_address, uplink_port, host(address), applied_at, lease_applied_at, bypass_cleared_at, created_at
		FROM router_access_points
		WHERE id = $1 AND org_id = $2 AND router_id = $3
	`, apID, orgID, routerID).Scan(&ap.ID, &ap.Name, &ap.MACAddress, &ap.UplinkPort, &address, &ap.AppliedAt, &ap.LeaseAppliedAt, &ap.BypassClearedAt, &ap.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return AccessPoint{}, ErrNotFound
	}
	if err != nil {
		return AccessPoint{}, err
	}
	if address != nil {
		ap.Address = *address
	}
	decorateAccessPoint(&ap)
	return ap, nil
}

func validateAccessPointName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 40 {
		return "", fmt.Errorf("%w: name is required and must be 40 characters or fewer", ErrInvalidInput)
	}
	if strings.ContainsAny(name, "\r\n\t") {
		return "", fmt.Errorf("%w: name cannot contain line breaks", ErrInvalidInput)
	}
	return name, nil
}
