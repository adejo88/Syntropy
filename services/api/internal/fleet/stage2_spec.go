package fleet

import (
	"fmt"
	"net"
	"strings"
)

// Stage-2 service modes the operator can enable on distinct interfaces / VLANs.
const (
	ServiceModeHotspot = "hotspot"
	ServiceModePPPoE   = "pppoe"
	ServiceModeIPoE    = "ipoe"

	WANTypeDHCP   = "dhcp"
	WANTypeStatic = "static"
	WANTypePPPoE  = "pppoe_client"

	GuestHotspotBridge = "bridge-syntropy-hs"
	GuestPPPoEBridge   = "bridge-syntropy-pppoe"
	GuestIPoEBridge    = "bridge-syntropy-ipoe"

	DefaultTimezone  = "Africa/Lagos"
	DefaultNTPServer = "time.cloudflare.com"
	// RadiusInterim "received" makes the router use the Acct-Interim-Interval
	// RADIUS returns (60 s, radiuswriter/attrs.go). A fixed 5m outran the 150 s
	// simultaneous-use window and acctsync CloseStale.
	RadiusInterim = "received"
	// MacCookieTimeout lets a returning phone log in by MAC cookie for the
	// longest voucher we sell. RADIUS Session-Timeout still ends the session.
	MacCookieTimeout = "31d"
	// HotspotProfileSharedUsers is set high so RADIUS Simultaneous-Use /
	// Mikrotik-Rate-Limit from the voucher/plan are authoritative. The
	// factory default of 1 would cap every voucher at one device.
	HotspotProfileSharedUsers = "999"

	// RFC1918 per-service allocation spaces. Each router in an org gets
	// the next free /24 in these ranges. They are chosen to stay clear of:
	//   - 192.168.88.0/24  MikroTik defconf LAN
	//   - 10.0.0.0/24 and 10.66.0.0/24  typical Syntropy WireGuard tunnels
	//   - 100.64.0.0/10  RFC 6598 CGNAT (syntropy-cgnat / upstream CGNAT)
	DefaultHotspotBlock = "10.20.0.0/16"
	DefaultPPPoEBlock   = "10.21.0.0/16"
	DefaultIPoEBlock    = "10.22.0.0/16"
)

// Stage2Spec is the operator-chosen desired state. Version 2 adds service
// modes, WAN type, and operations fields while remaining backward compatible
// with the flat v1 fields written at paste time.
type Stage2Spec struct {
	Version     int    `json:"version,omitempty"`
	DisplayName string `json:"display_name,omitempty"`
	Identity    string `json:"identity,omitempty"`
	SiteID      string `json:"site_id,omitempty"`

	WANInterface string `json:"wan_interface"`
	WANType      string `json:"wan_type,omitempty"` // dhcp | static | pppoe_client
	WANAddress   string `json:"wan_address,omitempty"`
	WANGateway   string `json:"wan_gateway,omitempty"`
	WANDNS       string `json:"wan_dns,omitempty"`
	WANPPPoEUser string `json:"wan_pppoe_user,omitempty"`
	// WANPPPoEPass is write-only in API responses (redacted on GET).
	WANPPPoEPass string `json:"wan_pppoe_password,omitempty"`
	WANPPPoESet  bool   `json:"wan_pppoe_password_set,omitempty"`

	MgmtPort string `json:"mgmt_port,omitempty"`

	Timezone      string `json:"timezone,omitempty"`
	NTPServers    string `json:"ntp_servers,omitempty"` // comma-separated
	SyslogEnabled bool   `json:"syslog_enabled,omitempty"`

	Services []Stage2Service `json:"services,omitempty"`
	Wifi     *Stage2Wifi     `json:"wifi,omitempty"`

	// Legacy shims (v1). Normalize() lifts these into Services when empty
	// and keeps them in sync with the first hotspot service.
	HotspotDNSName  string   `json:"hotspot_dns_name,omitempty"`
	HSGatewayCIDR   string   `json:"hs_gateway_cidr,omitempty"`
	HSPoolRanges    string   `json:"hs_pool_ranges,omitempty"`
	BridgePorts     []string `json:"bridge_ports,omitempty"`
	CompleteSiteKit bool     `json:"complete_site_kit,omitempty"`
	WifiEnabled     bool     `json:"wifi_enabled,omitempty"`
	WifiSSID        string   `json:"wifi_ssid,omitempty"`
	WifiIface       string   `json:"wifi_iface,omitempty"`
	WifiCountry     string   `json:"wifi_country,omitempty"`
	NasIdentifier   string   `json:"nas_identifier,omitempty"`
	PortalSlug      string   `json:"portal_slug,omitempty"`
	PortalHost      string   `json:"portal_host,omitempty"`
	// APIHost is the public API hostname for the pre-auth allowlist. The
	// server sets it when building a plan; it is not an operator field.
	APIHost string `json:"api_host,omitempty"`
	// AdminUser and AdminPass are the stored named admin. The server fills
	// them at apply time and never returns the password to the browser.
	AdminUser string `json:"-"`
	AdminPass string `json:"-"`

	// AllowUnlistedInterfaces lets the operator confirm a typed name that
	// is not in the last enroll inventory (rare; day-2 after a hardware add).
	AllowUnlistedInterfaces bool `json:"allow_unlisted_interfaces,omitempty"`
}

// Stage2Service is one customer-plane service on a set of interfaces / VLAN.
type Stage2Service struct {
	Mode            string   `json:"mode"` // hotspot | pppoe | ipoe
	Enabled         bool     `json:"enabled"`
	Beta            bool     `json:"beta,omitempty"`
	Interfaces      []string `json:"interfaces,omitempty"`
	VLANID          int      `json:"vlan_id,omitempty"`
	BridgeName      string   `json:"bridge_name,omitempty"`
	GatewayCIDR     string   `json:"gateway_cidr,omitempty"`
	PoolRanges      string   `json:"pool_ranges,omitempty"`
	CompleteSiteKit bool     `json:"complete_site_kit,omitempty"`

	// Hotspot
	DNSName      string   `json:"dns_name,omitempty"`
	HTTPS        bool     `json:"https,omitempty"`
	Certificate  string   `json:"certificate,omitempty"`
	WalledGarden []string `json:"walled_garden,omitempty"`
	Branding     string   `json:"branding,omitempty"`

	// PPPoE server
	ServiceName  string `json:"service_name,omitempty"`
	LocalAddress string `json:"local_address,omitempty"`
}

// Stage2Wifi is shown only when enroll reported a wireless radio.
type Stage2Wifi struct {
	Enabled bool   `json:"enabled"`
	SSID    string `json:"ssid,omitempty"`
	Iface   string `json:"iface,omitempty"`
	Country string `json:"country,omitempty"`
}

// Stage2Issue is a validation finding for the wizard / API.
type Stage2Issue struct {
	Field    string `json:"field"`
	Code     string `json:"code"`
	Message  string `json:"message"`
	Severity string `json:"severity"` // error | warning
}

// SpecValidationError wraps blocking issues.
type SpecValidationError struct {
	Issues []Stage2Issue
}

func (e *SpecValidationError) Error() string {
	if e == nil || len(e.Issues) == 0 {
		return "invalid configuration"
	}
	parts := make([]string, 0, len(e.Issues))
	for _, iss := range e.Issues {
		if iss.Severity == "error" {
			parts = append(parts, iss.Message)
		}
	}
	if len(parts) == 0 {
		return "invalid configuration"
	}
	return strings.Join(parts, "; ")
}

func (e *SpecValidationError) Unwrap() error { return ErrInvalidInput }

// Stage2DiffLine is one field-level change for the preview.
type Stage2DiffLine struct {
	Field  string `json:"field"`
	Before string `json:"before"`
	After  string `json:"after"`
}

// reservedCustomerBlocks must never be used as a guest/customer subnet.
// 10.0.0.0/24 and 10.66.0.0/24 are reserved even when this org's tunnel
// lives elsewhere, so a default never collides with a typical Syntropy hub.
var reservedCustomerBlocks = mustParseCIDRs(
	"192.168.88.0/24",
	"100.64.0.0/10",
	"10.0.0.0/24",
	"10.66.0.0/24",
	"127.0.0.0/8",
	"169.254.0.0/16",
	"224.0.0.0/4",
	"240.0.0.0/4",
	"0.0.0.0/8",
)

func mustParseCIDRs(cidrs ...string) []*net.IPNet {
	out := make([]*net.IPNet, 0, len(cidrs))
	for _, c := range cidrs {
		_, n, err := net.ParseCIDR(c)
		if err != nil {
			panic(err)
		}
		out = append(out, n)
	}
	return out
}

// Normalize lifts v1 shims into Services and fills defaults that validation
// can assume are present (WAN type, version, identity alias).
func (s *Stage2Spec) Normalize() {
	if s == nil {
		return
	}
	if s.Version == 0 {
		s.Version = 2
	}
	if strings.TrimSpace(s.Identity) == "" {
		s.Identity = strings.TrimSpace(s.NasIdentifier)
	}
	if strings.TrimSpace(s.NasIdentifier) == "" {
		s.NasIdentifier = strings.TrimSpace(s.Identity)
	}
	s.WANInterface = sanitizeWANIface(s.WANInterface)
	if s.WANType == "" {
		s.WANType = WANTypeDHCP
	}
	s.WANType = strings.ToLower(strings.TrimSpace(s.WANType))
	if s.Timezone == "" {
		s.Timezone = DefaultTimezone
	}
	if strings.TrimSpace(s.NTPServers) == "" {
		s.NTPServers = DefaultNTPServer
	}
	if len(s.Services) == 0 {
		if s.HSGatewayCIDR != "" || s.HotspotDNSName != "" || len(s.BridgePorts) > 0 || s.CompleteSiteKit || s.PortalHost != "" {
			s.Services = []Stage2Service{{
				Mode:            ServiceModeHotspot,
				Enabled:         true,
				Interfaces:      append([]string(nil), s.BridgePorts...),
				GatewayCIDR:     s.HSGatewayCIDR,
				PoolRanges:      s.HSPoolRanges,
				DNSName:         s.HotspotDNSName,
				CompleteSiteKit: s.CompleteSiteKit,
			}}
		}
	}
	for i := range s.Services {
		svc := &s.Services[i]
		svc.Mode = strings.ToLower(strings.TrimSpace(svc.Mode))
		if svc.BridgeName == "" {
			svc.BridgeName = defaultBridgeForMode(svc.Mode)
		}
		if svc.Mode == ServiceModeHotspot && svc.DNSName == "" {
			svc.DNSName = s.HotspotDNSName
			if svc.DNSName == "" {
				svc.DNSName = DefaultHotspotDNSName
			}
		}
		if svc.Mode == ServiceModePPPoE || svc.Mode == ServiceModeIPoE {
			svc.Beta = true
		}
		// HTTPS is only meaningful with a configured certificate name.
		// A public FQDN without a cert still stays HTTP so we never ship
		// a self-signed default that breaks captive-portal detection.
		if svc.HTTPS && strings.TrimSpace(svc.Certificate) == "" {
			svc.HTTPS = false
		}
		svc.Interfaces = filterBridgeablePorts(svc.Interfaces)
	}
	if hs := s.FirstService(ServiceModeHotspot); hs != nil {
		s.HotspotDNSName = hs.DNSName
		s.HSGatewayCIDR = hs.GatewayCIDR
		s.HSPoolRanges = hs.PoolRanges
		s.BridgePorts = append([]string(nil), hs.Interfaces...)
		s.CompleteSiteKit = hs.CompleteSiteKit
	}
	if s.Wifi != nil {
		s.WifiEnabled = s.Wifi.Enabled
		s.WifiSSID = s.Wifi.SSID
		s.WifiIface = s.Wifi.Iface
		s.WifiCountry = s.Wifi.Country
	} else if s.WifiEnabled || s.WifiSSID != "" {
		s.Wifi = &Stage2Wifi{Enabled: s.WifiEnabled, SSID: s.WifiSSID, Iface: s.WifiIface, Country: s.WifiCountry}
	}
}

// FirstService returns the first service of the given mode, or nil.
func (s Stage2Spec) FirstService(mode string) *Stage2Service {
	for i := range s.Services {
		if s.Services[i].Mode == mode && s.Services[i].Enabled {
			return &s.Services[i]
		}
	}
	for i := range s.Services {
		if s.Services[i].Mode == mode {
			return &s.Services[i]
		}
	}
	return nil
}

// EnabledServices is the subset the operator turned on.
func (s Stage2Spec) EnabledServices() []Stage2Service {
	var out []Stage2Service
	for _, svc := range s.Services {
		if svc.Enabled {
			out = append(out, svc)
		}
	}
	return out
}

func defaultBridgeForMode(mode string) string {
	switch mode {
	case ServiceModePPPoE:
		return GuestPPPoEBridge
	case ServiceModeIPoE:
		return GuestIPoEBridge
	default:
		return GuestHotspotBridge
	}
}

func defaultBlockForMode(mode string) string {
	switch mode {
	case ServiceModePPPoE:
		return DefaultPPPoEBlock
	case ServiceModeIPoE:
		return DefaultIPoEBlock
	default:
		return DefaultHotspotBlock
	}
}

// RedactSecrets returns a copy safe to send to the UI. The PPPoE password
// is never echoed; only a "set" flag is returned.
func (s Stage2Spec) RedactSecrets() Stage2Spec {
	out := s
	if strings.TrimSpace(out.WANPPPoEPass) != "" {
		out.WANPPPoESet = true
	}
	out.WANPPPoEPass = ""
	out.AdminPass = ""
	return out
}

// Stage2DefaultsInput is everything DefaultStage2Spec needs to pick
// safe, non-overlapping ranges and interfaces.
type Stage2DefaultsInput struct {
	RouterName    string
	NasIdentifier string
	SiteID        string
	SiteName      string
	SiteTimezone  string
	PortalSlug    string
	PortalHost    string
	WANInterface  string
	MgmtPort      string
	Inventory     []RouterInterface
	UsedCIDRs     []string // other org routers + this tunnel
	HasWireless   bool
}

// DefaultStage2Spec builds the one-click "Accept defaults" kit.
func DefaultStage2Spec(in Stage2DefaultsInput) Stage2Spec {
	wan := sanitizeWANIface(in.WANInterface)
	if wan == "" {
		wan = pickDefaultWAN(in.Inventory)
	}
	tz := strings.TrimSpace(in.SiteTimezone)
	if tz == "" {
		tz = DefaultTimezone
	}
	used := append([]string(nil), in.UsedCIDRs...)
	hsGW, hsPool := allocateServiceNet(DefaultHotspotBlock, used)
	used = append(used, hsGW)
	ppGW, ppPool := allocateServiceNet(DefaultPPPoEBlock, used)
	used = append(used, ppGW)
	ipGW, ipPool := allocateServiceNet(DefaultIPoEBlock, used)

	ssid := strings.TrimSpace(in.SiteName)
	if ssid == "" {
		ssid = strings.TrimSpace(in.RouterName)
	}
	if ssid == "" {
		ssid = "Syntropy"
	}
	wifiIface := pickWifiIface(in.Inventory)

	spec := Stage2Spec{
		Version:        2,
		DisplayName:    in.RouterName,
		Identity:       in.NasIdentifier,
		NasIdentifier:  in.NasIdentifier,
		SiteID:         in.SiteID,
		PortalSlug:     in.PortalSlug,
		PortalHost:     in.PortalHost,
		WANInterface:   wan,
		WANType:        WANTypeDHCP,
		MgmtPort:       in.MgmtPort,
		Timezone:       tz,
		NTPServers:     DefaultNTPServer,
		HotspotDNSName: DefaultHotspotDNSName,
		HSGatewayCIDR:  hsGW,
		HSPoolRanges:   hsPool,
		Services: []Stage2Service{
			{
				Mode:        ServiceModeHotspot,
				Enabled:     true,
				Interfaces:  nil, // operator must tick ports; no auto-claim
				GatewayCIDR: hsGW,
				PoolRanges:  hsPool,
				DNSName:     DefaultHotspotDNSName,
				HTTPS:       false,
			},
			{
				Mode:         ServiceModePPPoE,
				Enabled:      false,
				Beta:         true,
				GatewayCIDR:  ppGW,
				PoolRanges:   ppPool,
				ServiceName:  "syntropy",
				LocalAddress: strings.Split(ppGW, "/")[0],
			},
			{
				Mode:        ServiceModeIPoE,
				Enabled:     false,
				Beta:        true,
				GatewayCIDR: ipGW,
				PoolRanges:  ipPool,
			},
		},
	}
	if in.HasWireless || wifiIface != "" {
		spec.Wifi = &Stage2Wifi{Enabled: false, SSID: ssid, Iface: wifiIface}
		spec.WifiSSID = ssid
		spec.WifiIface = wifiIface
	}
	spec.Normalize()
	return spec
}

func pickDefaultWAN(items []RouterInterface) string {
	for _, it := range items {
		if it.IsWANCandidate && !it.Disabled {
			return it.Name
		}
	}
	for _, it := range items {
		if strings.EqualFold(it.Name, "ether1") {
			return it.Name
		}
	}
	for _, it := range items {
		n := strings.ToLower(it.Name)
		if strings.HasPrefix(n, "ether") && !it.Disabled {
			return it.Name
		}
	}
	return "ether1"
}

func pickWifiIface(items []RouterInterface) string {
	for _, it := range items {
		if isWirelessIface(it) && !it.Disabled && !strings.EqualFold(it.Name, "wireless") {
			return it.Name
		}
	}
	return ""
}

func inventoryHasWireless(items []RouterInterface) bool {
	for _, it := range items {
		if isWirelessIface(it) {
			return true
		}
	}
	return false
}

func isWirelessIface(it RouterInterface) bool {
	t := strings.ToLower(it.Type)
	n := strings.ToLower(it.Name)
	return strings.Contains(t, "wlan") || strings.Contains(t, "wifi") ||
		strings.HasPrefix(n, "wlan") || strings.HasPrefix(n, "wifi") ||
		n == "wireless"
}

// allocateServiceNet returns the first unused /24 gateway (x.x.x.1/24) and
// pool (x.x.x.10-x.x.x.250) inside block (expected /16).
func allocateServiceNet(block string, used []string) (gwCIDR, pool string) {
	_, base, err := net.ParseCIDR(block)
	if err != nil {
		return "", ""
	}
	ones, bits := base.Mask.Size()
	if bits != 32 || ones > 24 {
		// Unexpected; fall back to first /24 of a hard-coded space.
		return "10.20.0.1/24", "10.20.0.10-10.20.0.250"
	}
	ip := base.IP.To4()
	if ip == nil {
		return "", ""
	}
	// Walk the third octet (for a /16) looking for a free /24.
	max := 1 << (24 - ones)
	if max > 256 {
		max = 256
	}
	for i := 0; i < max; i++ {
		cand := make(net.IP, 4)
		copy(cand, ip)
		// increment network by i * 256
		v := int(cand[0])<<24 | int(cand[1])<<16 | int(cand[2])<<8 | int(cand[3])
		v += i * 256
		cand[0] = byte(v >> 24)
		cand[1] = byte(v >> 16)
		cand[2] = byte(v >> 8)
		cand[3] = 0
		netCIDR := fmt.Sprintf("%s/24", cand.String())
		if cidrOverlapsAny(netCIDR, used) || cidrOverlapsReserved(netCIDR, nil) {
			continue
		}
		gw := fmt.Sprintf("%d.%d.%d.1/24", cand[0], cand[1], cand[2])
		pool = fmt.Sprintf("%d.%d.%d.10-%d.%d.%d.250", cand[0], cand[1], cand[2], cand[0], cand[1], cand[2])
		return gw, pool
	}
	return "", ""
}

func cidrOverlapsReserved(cidr string, extra []*net.IPNet) bool {
	n := parseMaybeCIDR(cidr)
	if n == nil {
		return false
	}
	for _, r := range reservedCustomerBlocks {
		if netsOverlap(n, r) {
			return true
		}
	}
	for _, r := range extra {
		if r != nil && netsOverlap(n, r) {
			return true
		}
	}
	return false
}

func cidrOverlapsAny(cidr string, others []string) bool {
	n := parseMaybeCIDR(cidr)
	if n == nil {
		return false
	}
	for _, o := range others {
		if m := parseMaybeCIDR(o); m != nil && netsOverlap(n, m) {
			return true
		}
	}
	return false
}

func parseMaybeCIDR(s string) *net.IPNet {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	if !strings.Contains(s, "/") {
		if ip := net.ParseIP(s); ip != nil {
			if ip.To4() != nil {
				s += "/32"
			} else {
				s += "/128"
			}
		} else {
			return nil
		}
	}
	_, n, err := net.ParseCIDR(s)
	if err != nil {
		return nil
	}
	return n
}

func netsOverlap(a, b *net.IPNet) bool {
	if a == nil || b == nil {
		return false
	}
	return a.Contains(b.IP) || b.Contains(a.IP)
}

func poolInCIDR(pool, gwCIDR string) bool {
	n := parseMaybeCIDR(gwCIDR)
	if n == nil {
		return false
	}
	pool = strings.TrimSpace(pool)
	if pool == "" {
		return false
	}
	parts := strings.Split(pool, "-")
	if len(parts) != 2 {
		return false
	}
	start := net.ParseIP(strings.TrimSpace(parts[0]))
	end := net.ParseIP(strings.TrimSpace(parts[1]))
	if start == nil || end == nil {
		return false
	}
	return n.Contains(start) && n.Contains(end)
}

func gatewayHost(gwCIDR string) string {
	s := strings.TrimSpace(gwCIDR)
	if i := strings.IndexByte(s, '/'); i > 0 {
		return s[:i]
	}
	return s
}

// CollectSpecCIDRs extracts every customer/WAN CIDR from a stored spec.
func CollectSpecCIDRs(spec Stage2Spec) []string {
	spec.Normalize()
	var out []string
	if spec.WANAddress != "" {
		out = append(out, spec.WANAddress)
	}
	for _, svc := range spec.Services {
		if strings.TrimSpace(svc.GatewayCIDR) != "" {
			out = append(out, svc.GatewayCIDR)
		}
	}
	if spec.HSGatewayCIDR != "" {
		out = append(out, spec.HSGatewayCIDR)
	}
	return out
}

// LockedInterfaceNames are never valid customer ports.
func LockedInterfaceNames(spec Stage2Spec) map[string]string {
	locked := map[string]string{
		"wg-syntropy": "management tunnel",
	}
	if w := sanitizeWANIface(spec.WANInterface); w != "" {
		locked[strings.ToLower(w)] = "WAN uplink"
	}
	if m := strings.ToLower(strings.TrimSpace(spec.MgmtPort)); m != "" {
		locked[m] = "management / OOB port"
	}
	return locked
}

func isLockedIface(name string, locked map[string]string) (string, bool) {
	n := strings.ToLower(strings.TrimSpace(name))
	if n == "" {
		return "", false
	}
	if reason, ok := locked[n]; ok {
		return reason, true
	}
	if strings.HasPrefix(n, "wg-") {
		return "WireGuard interface", true
	}
	return "", false
}

// DiffStage2Spec is a field-level human diff. Secrets are never included.
func DiffStage2Spec(before, after Stage2Spec) []Stage2DiffLine {
	before.Normalize()
	after.Normalize()
	b, a := before.RedactSecrets(), after.RedactSecrets()
	var lines []Stage2DiffLine
	add := func(field, left, right string) {
		if left == right {
			return
		}
		lines = append(lines, Stage2DiffLine{Field: field, Before: left, After: right})
	}
	add("display_name", b.DisplayName, a.DisplayName)
	add("identity", b.Identity, a.Identity)
	add("wan_interface", b.WANInterface, a.WANInterface)
	add("wan_type", b.WANType, a.WANType)
	add("wan_address", b.WANAddress, a.WANAddress)
	add("wan_gateway", b.WANGateway, a.WANGateway)
	add("wan_dns", b.WANDNS, a.WANDNS)
	add("wan_pppoe_user", b.WANPPPoEUser, a.WANPPPoEUser)
	if b.WANPPPoESet != a.WANPPPoESet {
		add("wan_pppoe_password", boolSet(b.WANPPPoESet), boolSet(a.WANPPPoESet))
	}
	add("mgmt_port", b.MgmtPort, a.MgmtPort)
	add("timezone", b.Timezone, a.Timezone)
	add("ntp_servers", b.NTPServers, a.NTPServers)
	add("syslog_enabled", fmt.Sprintf("%t", b.SyslogEnabled), fmt.Sprintf("%t", a.SyslogEnabled))
	add("services", describeServices(b.Services), describeServices(a.Services))
	bw, aw := "", ""
	if b.Wifi != nil {
		bw = fmt.Sprintf("enabled=%t ssid=%s iface=%s country=%s", b.Wifi.Enabled, b.Wifi.SSID, b.Wifi.Iface, b.Wifi.Country)
	}
	if a.Wifi != nil {
		aw = fmt.Sprintf("enabled=%t ssid=%s iface=%s country=%s", a.Wifi.Enabled, a.Wifi.SSID, a.Wifi.Iface, a.Wifi.Country)
	}
	add("wifi", bw, aw)
	return lines
}

func boolSet(v bool) string {
	if v {
		return "set"
	}
	return "not set"
}

func describeServices(svcs []Stage2Service) string {
	parts := make([]string, 0, len(svcs))
	for _, s := range svcs {
		if !s.Enabled {
			continue
		}
		tag := s.Mode
		if s.Beta {
			tag += "(beta)"
		}
		ports := strings.Join(s.Interfaces, ",")
		if ports == "" {
			ports = "(no ports)"
		}
		https := ""
		if s.Mode == ServiceModeHotspot {
			if s.HTTPS && s.Certificate != "" {
				https = " https=" + s.Certificate
			} else {
				https = " https=off"
			}
		}
		vlan := ""
		if s.VLANID > 0 {
			vlan = fmt.Sprintf(" vlan=%d", s.VLANID)
		}
		parts = append(parts, fmt.Sprintf("%s %s %s pool=%s%s%s", tag, ports, s.GatewayCIDR, s.PoolRanges, vlan, https))
	}
	if len(parts) == 0 {
		return "(none)"
	}
	return strings.Join(parts, " | ")
}

func identityOK(s string) bool {
	s = strings.TrimSpace(s)
	if len(s) < 2 || len(s) > 64 {
		return false
	}
	for _, r := range s {
		if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '.' || r == '_' || r == '-' {
			continue
		}
		return false
	}
	return true
}
