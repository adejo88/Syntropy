package fleet

import (
	"fmt"
	"net"
	"strings"
	"time"
)

// netIsIP reports whether s is an IP literal (lab hosts switch fetches to
// plain http with no cert suffix).
func netIsIP(s string) bool {
	return net.ParseIP(s) != nil
}

// seedEnrollJSONExpr builds the RouterOS expression that assembles the enroll
// JSON body. In a TOP-LEVEL RouterOS expression a literal quote is escaped
// with one backslash; the escape sequence is synthesized at runtime (char 92)
// so this source carries no ambiguous backslash literals. The emitted
// expression decodes, at RouterOS runtime, to valid JSON.
func seedEnrollJSONExpr() string {
	bs := string(rune(92)) // backslash
	q := bs + `"`          // RouterOS escaped quote
	j := func(s string) string { return `"` + s + `"` }
	return "(" + j(`{`+q+`token`+q+`:`+q) + ` . $` + seedVarToken + ` . ` +
		j(q+`,`+q+`uuid`+q+`:`+q) + ` . $` + seedVarUUID + ` . ` +
		j(q+`,`+q+`pubkey`+q+`:`+q) + ` . $` + seedVarPubKey + ` . ` +
		j(q+`,`+q+`board`+q+`:`+q) + ` . [/system resource get board-name] . ` +
		j(q+`,`+q+`ros`+q+`:`+q) + ` . [:pick [/system resource get version] 0 [:find [/system resource get version] " "]] . ` +
		j(q+`}`) + ")"
}

// BootstrapModeSeed (EN-15): the seed profile — no server-side key material,
// no embedded long-lived secrets. The device generates its own WireGuard
// keypair, exchanges the enrollment token for per-router credentials at
// POST /v1/edge/enroll, and applies the configure body from response globals.
const BootstrapModeSeed BootstrapMode = "seed"

// seedVars are the RouterOS globals the enroll response is parsed into. The
// names are part of the wire contract between RenderSeedRSC and the enroll
// response keys (buildEnrollResponse).
const (
	seedFnField      = "synField"
	seedVarBody      = "synEnrollBody"
	seedVarToken     = "synEnrollToken"
	seedVarUUID      = "synEnrollUUID"
	seedVarPubKey    = "synPubKey"
	seedVarTunnelIP  = "synTunnelIP"
	seedVarSubnet    = "synTunnelSubnet"
	seedVarHubHost   = "synHubHost"
	seedVarHubPort   = "synHubPort"
	seedVarHubKey    = "synHubPubKey"
	seedVarHubCoa    = "synHubCoaIP"
	seedVarRadHost   = "synRadiusHost"
	seedVarRadAuth   = "synRadiusAuthPort"
	seedVarRadAcct   = "synRadiusAcctPort"
	seedVarRadSecret = "synRadiusSecret"
	seedVarEdgeUser  = "synEdgeUser"
	seedVarEdgePass  = "synEdgePass"
	seedVarMacAuth   = "synMacAuth"
	seedVarAdminUser = "synAdminUser"
	seedVarAdminPass = "synAdminPass"
	seedVarSyslog    = "synSyslogHost"
	seedVarSysTarget = "synSyslogTarget"
	seedVarHubErr    = "synHubPeerError"
)

// RenderSeedRSC renders the enrollment-based bootstrap (EN-15). One paste:
// WAN/DNS → CA → keyless WireGuard interface (RouterOS auto-generates the
// keypair; the private key never leaves the device) → enroll (single-use
// token + public key in, flat key=value credentials out) → the configure
// body driven by parsed globals. Enrollment failure aborts the import with a
// clear message — the operator re-runs the install command rather than
// converging a half-configured board. The telemetry scheduler is
// deliberately NOT installed here: it is pushed over the tunnel once the
// router is Online (MetricsEnableOps in the auto-hardening chain), which
// keeps token-bearing URLs out of the artifact entirely.
func RenderSeedRSC(p BootstrapParams, issue EnrollIssue, enrollURL string) string {
	ka := 25
	if p.PersistentKeepalive > 0 {
		ka = p.PersistentKeepalive
	}
	bridge := p.BridgeName
	if bridge == "" {
		bridge = "bridge-syntropy-hs"
	}
	wan := p.WANInterface
	if wan == "" {
		wan = "ether1"
	}
	hsGW := p.HSGatewayCIDR
	if hsGW == "" {
		hsGW = "10.10.0.1/24"
	}
	hsPool := p.HSPoolRanges
	if hsPool == "" {
		hsPool = "10.10.0.10-10.10.0.250"
	}
	wgPort := portOnly(p.WGEndpoint, "51820")
	ntp := p.NTPPrimary
	if ntp == "" {
		ntp = "ng.pool.ntp.org"
	}
	dns1 := p.DNSPrimary
	if dns1 == "" {
		dns1 = "1.1.1.1"
	}
	dns2 := p.DNSSecondary
	if dns2 == "" {
		dns2 = "8.8.8.8"
	}
	apiFQDN := hostOnlyNoPort(p.APIHost)
	portalFQDN := hostOnlyNoPort(p.PortalHost)
	dnsName := strings.TrimSpace(p.HotspotDNSName)
	if dnsName == "" {
		dnsName = DefaultHotspotDNSName
	}
	safePorts := filterBridgePorts(p.BridgePorts, wan)
	mgmtPort := strings.TrimSpace(p.MgmtPort)
	if mgmtPort == wan || strings.ContainsAny(mgmtPort, " \t\n\";\\") {
		mgmtPort = ""
	}
	if len(safePorts) == 0 {
		safePorts = defaultCustomerPorts(wan, mgmtPort)
	}
	wifiCountry := strings.TrimSpace(p.WifiCountry)
	if wifiCountry == "" {
		wifiCountry = "Nigeria"
	}
	wifiIface := strings.TrimSpace(p.WifiIface)
	caTrusted := strings.TrimSpace(p.EdgeCACertURL) != ""
	enrollURL = strings.TrimSpace(enrollURL)
	certCheck := fetchCertCheck(enrollURL, p.InsecureFetch, caTrusted)
	enrollMode := "https"
	if u := hostOnlyNoPort(enrollURL); u == "" || netIsIP(u) {
		enrollMode = "http"
		certCheck = ""
	}
	nasEsc := escapeRSC(p.NasIdentifier)

	var b strings.Builder
	fmt.Fprintf(&b, "# =============================================================================\n")
	fmt.Fprintf(&b, "# Syntropy bootstrap v10.2-seed - RouterOS 7+ (enrollment profile)\n")
	fmt.Fprintf(&b, "# mode=seed  identity=%s  api=%s\n", p.NasIdentifier, apiFQDN)
	fmt.Fprintf(&b, "# router=%s  generated-at=%s\n", p.RouterID, time.Now().UTC().Format(time.RFC3339))
	fmt.Fprintf(&b, "# =============================================================================\n")
	fmt.Fprintf(&b, "# ENROLLMENT: this script carries a SINGLE-USE token (expires %s).\n", issue.ExpiresAt.UTC().Format(time.RFC3339))
	b.WriteString("# The router generates its own WireGuard keypair - the private key never\n")
	b.WriteString("# leaves this device. The enroll exchange returns the per-router config.\n")
	b.WriteString("# If the token has expired, regenerate the seed script in Syntropy Admin.\n")
	b.WriteString("# AFTER IMPORT: attach customer LAN/AP uplinks (see the footer port map).\n")
	b.WriteString("# Terminal output: one SYNTROPY: line per step; details in the device log:\n")
	b.WriteString("#   /log print where message~\"SYNTROPY\"\n\n")

	writeMilestone(&b, "Starting Syntropy seed bootstrap - enroll and configure...")

	// Safety gate (same contract as RenderRSC; inline version read because
	// /import runs each line as its own job - nothing crosses a line boundary).
	b.WriteString(":if ([:pick [/system resource get version] 0 1] != \"7\") do={\n")
	b.WriteString("  :put \"SYNTROPY: requires RouterOS 7.x - aborting, nothing was changed. (see log for the found version)\"\n")
	b.WriteString("  :log error (\"SYNTROPY: bootstrap requires RouterOS 7.x, found \" . [/system resource get version] . \" - aborted\")\n")
	b.WriteString("  :error \"SYNTROPY: requires RouterOS 7.x\"\n")
	b.WriteString("}\n")
	b.WriteString(":do { /export compact file=pre-syntropy } on-error={ :log warning \"SYNTROPY: pre-change export failed (flash full?) - continuing without a snapshot\" }\n")
	b.WriteString(":global synMgmtPortOK\n")
	b.WriteString(":set synMgmtPortOK false\n\n")

	// 0. WAN + DNS + CA (identical preamble to the keyed bootstrap).
	writeStep(&b, "[1/9] Configuring WAN interface ("+wan+") and DNS servers ("+dns1+", "+dns2+")")
	b.WriteString(":do { /interface list add name=WAN comment=syntropy-wan } on-error={}\n")
	fmt.Fprintf(&b, ":do { /interface list member add list=WAN interface=%s comment=syntropy-wan } on-error={}\n", wan)
	b.WriteString(":do { /interface list add name=LAN comment=syntropy-lan } on-error={}\n")
	b.WriteString(":do { /interface list add name=MGMT comment=syntropy-mgmt-list } on-error={}\n")
	resolveHost := hostOnly(p.WGEndpoint)
	if resolveHost == "" || netIsIP(resolveHost) {
		resolveHost = "one.one.one.one"
	}
	writeCleanRouterWANAndDNS(&b, wan, dns1, dns2, resolveHost)
	if caURL := strings.TrimSpace(p.EdgeCACertURL); caURL != "" {
		b.WriteString("# --- Trust anchor: import the Syntropy root CA (EN-01) ---\n")
		fmt.Fprintf(&b, ":do { /tool fetch url=\"%s\" mode=https check-certificate=no dst-path=\"syntropy-root.crt\" } on-error={ :log error \"SYNTROPY: CA download failed - HTTPS fetches stay unvalidated\" }\n", caURL)
		b.WriteString(":do { /certificate import file-name=syntropy-root.crt name=syntropy-ca passphrase=\"\" } on-error={ :log error \"SYNTROPY: CA import failed - HTTPS fetches stay unvalidated\" }\n\n")
	}

	// 1. WireGuard interface, keyless: RouterOS auto-generates the keypair.
	writeStep(&b, "[2/9] Creating WireGuard interface (device-generated keypair)")
	b.WriteString("# --- 1. WireGuard management tunnel (device-generated keys) ---\n")
	b.WriteString(":do { /interface wireguard remove [find name=wg-syntropy] } on-error={}\n")
	b.WriteString("/interface wireguard add listen-port=13231 mtu=1420 name=wg-syntropy comment=syntropy-mgmt\n")
	fmt.Fprintf(&b, ":global %s [/interface wireguard get [find name=wg-syntropy] public-key]\n", seedVarPubKey)
	fmt.Fprintf(&b, ":if ([:len $%s] = 0) do={ :log error \"SYNTROPY: could not read the WG public key\"; :error \"SYNTROPY: keypair unavailable\" }\n\n", seedVarPubKey)

	// 2. Enroll: exchange token + public key for the per-router config.
	writeStep(&b, "[3/9] Enrolling with Syntropy (single-use token)")
	fmt.Fprintf(&b, ":global %s \"%s\"\n", seedVarToken, escapeRSC(issue.Token))
	b.WriteString(":global " + seedVarBody + "\n")
	b.WriteString(":set " + seedVarBody + " \"\"\n")
	// NOTE on escaping: this is a TOP-LEVEL script line (no source="…" wrap),
	// so JSON quotes need exactly one backslash in the file — the RouterOS
	// expression decodes \" to " and the posted body is valid JSON.
	fmt.Fprintf(&b, ":global %s \"%s\"\n", seedVarUUID, nasEsc)
	// 2026-10-06 field fix: write the response to a FILE and read it back with
	// /file get contents. The previous `output=user as-value` + (->"data") combo
	// is version-sensitive and silently yields an empty body on some RouterOS 7
	// builds, which masked the server's rejection reason entirely (and RouterOS
	// throws on non-2xx, so business rejections now arrive as HTTP 200 + body).
	fmt.Fprintf(&b, ":do { /tool fetch url=\"%s\" mode=%s%s http-method=post http-data=%s http-header-field=\"Content-Type: application/json\" dst-path=\"syn-enroll.res\" } on-error={ :log error \"SYNTROPY: enroll request failed - check WAN/DNS and re-run the install command\" }\n",
		enrollURL, enrollMode, certCheck, seedEnrollJSONExpr())
	// Read the stored response into the body global, then clean up.
	b.WriteString(":if ([:len [/file find where name=\"syn-enroll.res\"]] > 0) do={\n")
	fmt.Fprintf(&b, "  :set %s [/file get syn-enroll.res contents]\n", seedVarBody)
	b.WriteString("  :do { /file remove [find where name=\"syn-enroll.res\"] } on-error={}\n")
	b.WriteString("}\n")
	// The response parser: a global function so it survives /import's
	// one-command-per-line execution. Values never contain their own key.
	fmt.Fprintf(&b, ":global %s do={ :local body $1; :local key $2; :local pos [:find $body ($key . \"=\")]; :if ([:typeof $pos] = \"nil\") do={ :return \"\" }; :local rest [:pick $body ($pos + [:len $key] + 1) [:len $body]]; :local eol [:find $rest \"\\n\"]; :if ([:typeof $eol] = \"nil\") do={ :set eol [:len $rest] }; :if ($eol > 0) do={ :if ([:pick $rest ($eol - 1) $eol] = \"\\r\") do={ :set eol ($eol - 1) } }; :return [:pick $rest 0 $eol] }\n", seedFnField)
	b.WriteString(":if ([:len $" + seedVarBody + "] = 0) do={ :log error \"SYNTROPY: enrollment got no response - fix connectivity and re-run the install command\"; :error \"SYNTROPY: enrollment failed\" }\n")
	b.WriteString(":if ([:typeof [:find $" + seedVarBody + " \"error=ENROLL_REJECTED\"]] != \"nil\") do={ :log error (\"SYNTROPY: enrollment rejected by server - check the token is fresh and reissue if needed\"); :error \"SYNTROPY: enrollment rejected - reissue the seed script\" }\n")
	for _, kv := range []struct{ varName, key string }{
		{seedVarTunnelIP, "tunnel_ip"},
		{seedVarSubnet, "tunnel_subnet"},
		{seedVarHubHost, "hub_endpoint_host"},
		{seedVarHubPort, "hub_endpoint_port"},
		{seedVarHubKey, "hub_pubkey"},
		{seedVarHubCoa, "hub_coa_ip"},
		{seedVarRadHost, "radius_host"},
		{seedVarRadAuth, "radius_auth_port"},
		{seedVarRadAcct, "radius_acct_port"},
		{seedVarRadSecret, "radius_secret"},
		{seedVarEdgeUser, "edge_user"},
		{seedVarEdgePass, "edge_password"},
		{seedVarMacAuth, "mac_auth_password"},
		{seedVarAdminUser, "admin_user"},
		{seedVarAdminPass, "admin_password"},
		{seedVarSyslog, "syslog_host"},
		{seedVarHubErr, "hub_peer_error"},
	} {
		fmt.Fprintf(&b, ":global %s\n:set %s [$%s $%s \"%s\"]\n", kv.varName, kv.varName, seedFnField, seedVarBody, kv.key)
	}
	fmt.Fprintf(&b, ":if ([:len $%s] = 0) do={ :log error (\"SYNTROPY: enrollment rejected - \" . $%s); :error \"SYNTROPY: enrollment rejected - check Admin → Sites\" }\n\n", seedVarTunnelIP, seedVarBody)
	fmt.Fprintf(&b, ":if ([:len $%s] > 0) do={ :log warning (\"SYNTROPY: hub peer registration failed - tunnel will not come up until this is fixed: \" . $%s) }\n\n", seedVarHubErr, seedVarHubErr)

	// The hub can reach :8728 as soon as the tunnel address is installed below.
	// Create the API user first, or that first poll is logged on the router as
	// a critical login failure for syntropy-edge.
	fmt.Fprintf(&b, ":if ([:len $%s] > 0) do={\n", seedVarEdgePass)
	b.WriteString("  :global " + seedVarEdgeUser + "\n")
	b.WriteString("  :global " + seedVarEdgePass + "\n")
	b.WriteString("  :do { /user group add name=syntropy-edge policy=" + stage1EdgeGroupPolicy + " } on-error={}\n")
	b.WriteString("  :do { /user group set [find name=syntropy-edge] policy=" + stage1EdgeGroupPolicy + " } on-error={}\n")
	fmt.Fprintf(&b, "  :do { /user add name=$%s password=$%s group=syntropy-edge comment=syntropy-metrics } on-error={\n", seedVarEdgeUser, seedVarEdgePass)
	fmt.Fprintf(&b, "    :do { /user set [find name=$%s] password=$%s } on-error={ :log error \"SYNTROPY: edge API user was not created\" }\n", seedVarEdgeUser, seedVarEdgePass)
	b.WriteString("  }\n")
	b.WriteString("  /ip service set api disabled=no\n")
	b.WriteString("  :put \"SYNTROPY: edge API user ready\"\n")
	b.WriteString("}\n\n")

	// 3. WireGuard finalize (globals parsed above).
	writeStep(&b, "[4/9] Finalizing the management tunnel")
	b.WriteString(":do { /ip address remove [find interface=wg-syntropy comment=syntropy-mgmt] } on-error={}\n")
	fmt.Fprintf(&b, "/ip address add address=$%s interface=wg-syntropy comment=syntropy-mgmt\n", seedVarTunnelIP)
	b.WriteString(":do { /interface wireguard peers remove [find interface=wg-syntropy comment=syntropy-hub] } on-error={}\n")
	fmt.Fprintf(&b, "/interface wireguard peers add allowed-address=$%s endpoint-address=$%s endpoint-port=$%s interface=wg-syntropy public-key=$%s persistent-keepalive=%ds comment=syntropy-hub\n",
		seedVarSubnet, seedVarHubHost, seedVarHubPort, seedVarHubKey, ka)
	b.WriteString(":do { /ip route remove [find comment=syntropy-mgmt-route] } on-error={}\n")
	fmt.Fprintf(&b, "/ip route add dst-address=$%s gateway=wg-syntropy distance=1 comment=syntropy-mgmt-route\n\n", seedVarSubnet)

	// 4-8. Structural configure body — same emitters as the keyed bootstrap.
	hsNet, hsGWIP := splitCIDR(hsGW)
	writeStep(&b, "[5/9] Setting up Hotspot bridge ("+bridge+"), gateway IP ("+hsGW+"), and DHCP pool")
	writeHotspotBridgeAndDHCP(&b, bridge, hsGW, hsPool)
	capportHost := portalFQDN
	if strings.Count(p.PortalHost, ":") == 1 && hostOnlyNoPort(p.PortalHost) == portalFQDN {
		capportHost = p.PortalHost
	}
	writeCapportLease(&b, capportHost, p.PortalSlug)
	if dnsName != "" {
		b.WriteString("# Static DNS record for Hotspot login DNS name\n")
		fmt.Fprintf(&b, ":do { /ip dns static remove [find name=%s] } on-error={}\n", escapeRSC(dnsName))
		fmt.Fprintf(&b, "/ip dns static add name=%s address=%s comment=syntropy-hotspot-dns\n\n", escapeRSC(dnsName), hsGWIP)
	}
	writeStep(&b, "[6/9] Attaching customer LAN & AP uplink ports")
	writeCustomerBridgePorts(&b, safePorts, p.APUplinks)
	writeBridgeVLANTable(&b, safePorts, p.APUplinks)
	writeStep(&b, "Configuring management OOB (192.168.88.0/24)")
	writeMgmtOOB(&b, mgmtPort)

	// RADIUS client (credentials from the enroll response).
	writeStep(&b, "[7/9] Configuring FreeRADIUS client & incoming CoA")
	// BlastRADIUS (CVE-2024-3596): RouterOS >= 7.15 supports "Require Message
	// Auth" on the RADIUS client - enable it (and server-side
	// require_message_authenticator=yes) once no pre-7.15 device remains.
	b.WriteString(":do { /radius remove [find comment~\"syntropy\"] } on-error={}\n")
	fmt.Fprintf(&b, "/radius add service=hotspot,ppp address=$%s secret=$%s authentication-port=$%s accounting-port=$%s timeout=3s src-address=$%s comment=syntropy-radius\n",
		seedVarRadHost, seedVarRadSecret, seedVarRadAuth, seedVarRadAcct, seedVarTunnelIP)
	fmt.Fprintf(&b, "/radius add service=login address=$%s secret=$%s timeout=1s comment=syntropy-coa-source\n",
		seedVarHubCoa, seedVarRadSecret)
	b.WriteString("/radius incoming set accept=yes port=3799\n\n")

	// Hotspot profile + server (mac-auth applied only when issued).
	writeStep(&b, "[8/9] Configuring MikroTik Hotspot server with RADIUS authentication")
	b.WriteString(":do { /ip hotspot profile remove [find name=syntropy-profile] } on-error={}\n")
	fmt.Fprintf(&b, "/ip hotspot profile add name=syntropy-profile use-radius=yes nas-port-type=wireless-802.11 \\\n")
	b.WriteString("    radius-accounting=yes radius-interim-update=received \\\n")
	b.WriteString("    login-by=http-pap,mac,cookie,mac-cookie \\\n")
	fmt.Fprintf(&b, "    http-cookie-lifetime=1d html-directory=hotspot hotspot-address=%s dns-name=%s\n", hsGWIP, escapeRSC(dnsName))
	fmt.Fprintf(&b, ":if ([:len $%s] > 0) do={ :do { /ip hotspot profile set [find name=syntropy-profile] mac-auth-password=$%s } on-error={ :log warning \"SYNTROPY: mac-auth password apply failed\" } }\n", seedVarMacAuth, seedVarMacAuth)
	b.WriteString(":do { /ip hotspot remove [find name=hs-syntropy] } on-error={}\n")
	fmt.Fprintf(&b, "/ip hotspot add name=hs-syntropy interface=%s profile=syntropy-profile address-pool=hs-pool disabled=no idle-timeout=5m keepalive-timeout=none\n", GuestVLANName)
	WriteSingleDeviceEnforcement(&b, GuestVLANName, p.AntiSharing)
	for n := 1; n <= 10; n++ {
		// add creates a missing tier; set tunes one an older bootstrap made.
		tier := fmt.Sprintf("shared-users=%d transparent-proxy=no keepalive-timeout=none idle-timeout=none status-autorefresh=none add-mac-cookie=yes mac-cookie-timeout=%s", n, MacCookieTimeout)
		fmt.Fprintf(&b, ":do { /ip hotspot user profile add name=syntropy-%ddev %s } on-error={}\n", n, tier)
		fmt.Fprintf(&b, ":do { /ip hotspot user profile set [find name=syntropy-%ddev] %s } on-error={}\n", n, tier)
	}

	// Portal templates + walled garden + firewall + hardening + NTP.
	htmlFetchHost := portalFQDN
	if strings.Count(p.PortalHost, ":") == 1 && hostOnlyNoPort(p.PortalHost) == portalFQDN {
		htmlFetchHost = p.PortalHost
	}
	writeHotspotHTMLFetch(&b, htmlFetchHost, p.PortalSlug, caTrusted && !p.InsecureFetch)
	writeStep(&b, "[9/9] Applying firewall, hardening, and identity")
	b.WriteString(":do { /ip hotspot walled-garden remove [find comment~\"syntropy\"] } on-error={}\n")
	b.WriteString(":do { /ip hotspot walled-garden remove [find comment~\"paystack\"] } on-error={}\n")
	b.WriteString(":do { /ip hotspot walled-garden remove [find comment~\"monnify\"] } on-error={}\n")
	b.WriteString(":do { /ip hotspot walled-garden remove [find comment~\"opay\"] } on-error={}\n")
	b.WriteString(":do { /ip hotspot walled-garden ip remove [find comment~\"syntropy\"] } on-error={}\n")
	b.WriteString(":do { /ip hotspot walled-garden ip remove [find comment~\"paystack\"] } on-error={}\n")
	b.WriteString(":do { /ip hotspot walled-garden ip remove [find comment~\"monnify\"] } on-error={}\n")
	b.WriteString(":do { /ip hotspot walled-garden ip remove [find comment~\"opay\"] } on-error={}\n")
	b.WriteString(":do { /ip hotspot walled-garden ip remove [find comment~\"extra-allow\"] } on-error={}\n")
	for _, entry := range CanonicalWalledGarden(p.PortalHost, p.APIHost) {
		writeWalledGardenEntry(&b, entry.Host, entry.Comment)
	}
	for _, extra := range p.ExtraWalledGarden {
		writeWalledGardenEntry(&b, extra, "extra-allow")
	}
	b.WriteString("\n")
	writeBaseFirewall(&b, firewallArgs{wan: wan, localMgmt: "192.168.88.0/24", bridge: GuestVLANName, guestNet: hsNet, wgPort: wgPort, hubAddr: "$" + seedVarHubCoa, hotspotLayout: true})
	b.WriteString(fwAdd(fmt.Sprintf(`/ip firewall nat add chain=srcnat action=masquerade out-interface=%s comment=syntropy-nat`, wan)))
	b.WriteString(fwAdd(`/ip firewall nat add chain=srcnat action=masquerade out-interface=wg-syntropy comment=syntropy-nat-wg`))
	b.WriteString("\n")
	writeServiceHardening(&b)
	writeNTPClient(&b, ntp)

	// Named admin + syslog. The edge API user was created before the tunnel
	// address, so the hub's first login is not a failure.
	fmt.Fprintf(&b, ":if ([:len $%s] > 0) do={\n", seedVarAdminPass)
	fmt.Fprintf(&b, "  :do { /user remove [find name=$%s] } on-error={}\n", seedVarAdminUser)
	fmt.Fprintf(&b, "  :do { /user add name=$%s password=$%s group=full comment=syntropy-admin } on-error={ :do { /user set [find name=$%s] password=$%s group=full } on-error={} }\n",
		seedVarAdminUser, seedVarAdminPass, seedVarAdminUser, seedVarAdminPass)
	b.WriteString("}\n\n")
	fmt.Fprintf(&b, ":if ([:len $%s] > 0) do={\n", seedVarSyslog)
	fmt.Fprintf(&b, "  :global %s ($%s . \":514\")\n", seedVarSysTarget, seedVarSyslog)
	b.WriteString("  :do { /system logging remove [find action=syntropy-syslog] } on-error={}\n")
	b.WriteString("  :do { /system logging action remove [find name=syntropy-syslog] } on-error={}\n")
	fmt.Fprintf(&b, "  /system logging action add name=syntropy-syslog target=remote remote=$%s src-address=$%s\n", seedVarSysTarget, seedVarTunnelIP)
	b.WriteString("  /system logging add topics=info,warning,error action=syntropy-syslog\n")
	b.WriteString("}\n\n")

	if p.WifiEnabled {
		guestSSID := strings.TrimSpace(p.GuestSSID)
		if guestSSID == "" {
			guestSSID = strings.TrimSpace(p.WifiSSID)
		}
		if guestSSID == "" {
			guestSSID = DefaultGuestSSID
		}
		writeOnboardWifi(&b, bridge, wifiIface, guestSSID, wifiCountry)
	}

	// VLAN filtering, then identity. The address-move rollback stays armed until
	// filtering is actually on.
	writeVLANFiltering(&b)
	fmt.Fprintf(&b, "/system identity set name=\"%s\"\n", nasEsc)
	seedAdminPosture(&b, mgmtPort)
	b.WriteString(":do { /system scheduler remove [find name=syntropy-rollback] } on-error={}\n")
	b.WriteString(":put \"SYNTROPY: rollback timer disarmed - import complete\"\n\n")
	writeMilestone(&b, "seed bootstrap complete - the router is enrolled; confirm last-handshake in Syntropy Admin")

	// Footer (EN-04 port truth, seed variant).
	b.WriteString("# =============================================================================\n")
	b.WriteString("# ENROLLED - what happens next\n#\n")
	if len(safePorts) > 0 {
		fmt.Fprintf(&b, "# AP/customer uplinks: %s (hotspot bridge %s)\n", strings.Join(safePorts, ", "), bridge)
	} else {
		fmt.Fprintf(&b, "# Attach AP/customer uplinks: /interface bridge port add bridge=%s interface=<port> comment=syntropy-hs-port\n", bridge)
	}
	if mgmtPort != "" {
		fmt.Fprintf(&b, "# %s is OOB management (192.168.88.1) - NEVER a customer/AP port\n", mgmtPort)
	}
	fmt.Fprintf(&b, "# Mgmt: Winbox via WG (%s) or 192.168.88.1 OOB\n", "10.0.0.0/24")
	fmt.Fprintf(&b, "# Telemetry + hardening arrive over the tunnel once the hub sees the handshake.\n")
	b.WriteString("# =============================================================================\n")
	return b.String()
}

// seedAdminPosture is the EN-06 factory-admin block, global-aware: the named
// admin comes from the enroll response, so both the credential and the OOB
// lifeline must be present at runtime.
func seedAdminPosture(b *strings.Builder, mgmtPort string) {
	if strings.TrimSpace(mgmtPort) == "" {
		b.WriteString("# No OOB mgmt port in this render - factory `admin` is left enabled;\n")
		b.WriteString("# the auto-hardening push (RB-06) disables it once the tunnel is Online.\n\n")
		return
	}
	b.WriteString("# --- Factory admin posture (EN-06): disable `admin` only when the OOB\n")
	b.WriteString("# lifeline attached AND the enroll delivered the named admin credential.\n")
	fmt.Fprintf(b, ":if ($synMgmtPortOK && [:len $%s] > 0) do={\n", seedVarAdminPass)
	b.WriteString("  :do { /user set [find name=\"admin\"] disabled=yes } on-error={ :log warning \"SYNTROPY: factory admin disable failed - leaving enabled for RB-06 push\" }\n")
	b.WriteString("  :put \"SYNTROPY: factory admin disabled (named admin + OOB confirmed)\"\n")
	b.WriteString("} else={\n")
	b.WriteString("  :log warning \"SYNTROPY: OOB port attach failed or admin credential absent - factory admin left enabled for the auto-hardening push\"\n")
	b.WriteString("}\n\n")
}
