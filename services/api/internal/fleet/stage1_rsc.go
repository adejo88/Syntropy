package fleet

import (
	"fmt"
	"strings"
	"time"
)

// Staged bootstrap timings. The in-boot watchdog is a background :execute
// + :delay job (official Scheduler docs: start-time=startup with a non-zero
// interval does not run at startup — that was H3). 12 minutes covers WAN
// wait, enroll, hub peer registration, and confirm polls.
const (
	stage1WatchdogSeconds = 720
	stage1ConfirmTries    = 40
	stage1ConfirmDelay    = "15s"
	stage1InterfaceWait   = 15
	BootstrapTokenTTL     = 30 * time.Minute
	ConfirmTokenTTL       = 2 * time.Hour

	ProvisionStatusPendingPaste = "pending_paste"
	ProvisionStatusConnected    = "connected"
	ProvisionStatusConfiguring  = "configuring"
	ProvisionStatusReady        = "ready"
	ProvisionStatusFailed       = "failed"
)

// Stage1Params is the input for the lockout-safe first-stage script.
type Stage1Params struct {
	BootstrapParams
	Issue      EnrollIssue
	EnrollURL  string
	ConfirmURL string
	WatchdogS  int
}

// RenderStage1RSC renders the small first-stage script: unbridge WAN if
// needed, DHCP, binary backup, a delay-based rollback, WireGuard + enroll,
// additive management accepts, and a poll of the confirm endpoint that
// cancels the rollback once the hub has seen a handshake.
//
// It does not touch 192.168.88.1, factory LAN bridge ports, the admin
// user, or MAC-Winbox / neighbor discovery (C2–C4, H1).
func RenderStage1RSC(p Stage1Params) string {
	wan := sanitizeWANIface(p.WANInterface)
	if wan == "" {
		wan = "ether1"
	}
	watch := p.WatchdogS
	if watch <= 0 {
		watch = stage1WatchdogSeconds
	}
	ka := 25
	if p.PersistentKeepalive > 0 {
		ka = p.PersistentKeepalive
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
	caTrusted := strings.TrimSpace(p.EdgeCACertURL) != ""
	enrollURL := strings.TrimSpace(p.EnrollURL)
	confirmURL := strings.TrimSpace(p.ConfirmURL)
	certCheck := fetchCertCheck(enrollURL, p.InsecureFetch, caTrusted)
	enrollMode := "https"
	if u := hostOnlyNoPort(enrollURL); u == "" || netIsIP(u) {
		enrollMode = "http"
		certCheck = ""
	}
	confirmCheck := fetchCertCheck(confirmURL, p.InsecureFetch, caTrusted)
	confirmMode := "https"
	if u := hostOnlyNoPort(confirmURL); u == "" || netIsIP(u) {
		confirmMode = "http"
		confirmCheck = ""
	}
	nasEsc := escapeRSC(p.NasIdentifier)
	// Router listen-port is the official WireGuard default 13231, not the
	// hub's public endpoint port (often 51820).
	const wgListen = "13231"

	var b strings.Builder
	b.WriteString("# =============================================================================\n")
	b.WriteString("# Syntropy bootstrap v11-stage1 — RouterOS 7+ (lockout-safe lifeline)\n")
	fmt.Fprintf(&b, "# identity=%s  api=%s  router=%s\n", p.NasIdentifier, apiFQDN, p.RouterID)
	fmt.Fprintf(&b, "# generated-at=%s\n", time.Now().UTC().Format(time.RFC3339))
	b.WriteString("# This stage only: WAN DHCP, WireGuard management tunnel, enroll, confirm.\n")
	b.WriteString("# It does not move LAN ports, change the factory LAN address, disable admin, or\n")
	b.WriteString("# restrict MAC-Winbox / discovery. Guest/hotspot/hardening arrive in stage 2\n")
	b.WriteString("# over the tunnel after the hub sees a handshake.\n")
	b.WriteString("# A missing factory bridge/LAN (reset-configuration no-defaults=yes) is fine;\n")
	b.WriteString("# those steps are guarded. On a wiped board the pre-change backup is the empty\n")
	b.WriteString("# config — a rollback returns to no IP/DNS; reconnect with Winbox MAC.\n")
	fmt.Fprintf(&b, "# Enrollment token expires %s (single-use).\n", p.Issue.ExpiresAt.UTC().Format(time.RFC3339))
	b.WriteString("# =============================================================================\n\n")

	writeMilestone(&b, "Starting Syntropy stage 1 — management tunnel only")

	b.WriteString(":if ([:pick [/system resource get version] 0 1] != \"7\") do={\n")
	b.WriteString("  :put \"SYNTROPY: requires RouterOS 7.x - aborting, nothing was changed\"\n")
	b.WriteString("  :log error (\"SYNTROPY: stage1 requires RouterOS 7.x, found \" . [/system resource get version] . \" - aborted\")\n")
	b.WriteString("  :error \"SYNTROPY: requires RouterOS 7.x\"\n")
	b.WriteString("}\n\n")

	// Official boot-time advice: a script can start before all interfaces exist.
	b.WriteString("# Wait until interfaces appear (or 15s), then continue.\n")
	b.WriteString(":global synIfI; :set synIfI 0\n")
	fmt.Fprintf(&b, ":while ($synIfI < %d && [:len [/interface find]] < 2) do={\n", stage1InterfaceWait)
	b.WriteString("  :delay 1s\n")
	b.WriteString("  :set synIfI ($synIfI + 1)\n")
	b.WriteString("}\n\n")

	writeStep(&b, "Saving a binary backup (rollback unit; empty config on a wiped board)")
	b.WriteString(":do { /system backup save name=pre-syntropy-stage1 } on-error={ :log warning \"SYNTROPY: binary backup failed - continuing; rollback may be unavailable\" }\n")
	b.WriteString(":do { /export compact file=pre-syntropy-stage1 } on-error={}\n\n")

	// In-boot watchdog: :execute + :delay, not start-time=startup+interval (H3).
	// Confirmation sets $synStage1OK true so this job becomes a no-op.
	writeStep(&b, fmt.Sprintf("Arming in-boot rollback (%ds delay job)", watch))
	b.WriteString(":global synStage1OK\n")
	b.WriteString(":set synStage1OK false\n")
	fmt.Fprintf(&b, ":do { :execute script={\n")
	b.WriteString("  :global synStage1OK\n")
	fmt.Fprintf(&b, "  :delay %ds\n", watch)
	b.WriteString("  :if ([:typeof $synStage1OK] != \"boolean\" || $synStage1OK != true) do={\n")
	b.WriteString("    :log error \"SYNTROPY: stage1 confirm missed - loading pre-syntropy-stage1 backup\"\n")
	b.WriteString("    :put \"SYNTROPY: stage1 confirm missed - restoring pre-change backup\"\n")
	b.WriteString("    :do { /system backup load name=pre-syntropy-stage1 } on-error={ :log error \"SYNTROPY: backup load failed\" }\n")
	b.WriteString("  } else={ :log info \"SYNTROPY: stage1 confirm received - rollback skipped\" }\n")
	b.WriteString("} file=syntropy-stage1-watchdog.txt } on-error={ :log warning \"SYNTROPY: could not arm delay watchdog\" }\n\n")

	writeStep(&b, "WAN on "+wan+" (unbridge from factory bridge if needed, then DHCP)")
	b.WriteString(":do { /interface list add name=WAN comment=syntropy-wan } on-error={}\n")
	b.WriteString(":do { /interface list add name=LAN comment=syntropy-lan } on-error={}\n")
	fmt.Fprintf(&b, ":do { /interface set [find name=%s] disabled=no } on-error={}\n", wan)
	// Safe when the defconf bridge does not exist (no-defaults wipe).
	fmt.Fprintf(&b, ":do { :if ([:len [/interface bridge port find where interface=%s]] > 0) do={ /interface bridge port remove [find where interface=%s] } } on-error={}\n", wan, wan)
	fmt.Fprintf(&b, ":do { /interface list member add list=WAN interface=%s comment=syntropy-wan } on-error={}\n", wan)
	fmt.Fprintf(&b, ":if ([:len [/ip dhcp-client find where interface=%s]] = 0) do={\n", wan)
	fmt.Fprintf(&b, "  :do { /ip dhcp-client add interface=%s disabled=no use-peer-dns=yes use-peer-ntp=yes add-default-route=yes comment=syntropy-wan } on-error={}\n", wan)
	b.WriteString("}\n")
	fmt.Fprintf(&b, ":do { :if ([:len [/ip dns get servers]] = 0 && [:len [/ip dns get dynamic-servers]] = 0) do={ /ip dns set servers=%s,%s } } on-error={}\n", dns1, dns2)
	b.WriteString(":global synWanBound; :set synWanBound false\n")
	b.WriteString(":global synWanI; :set synWanI 0\n")
	fmt.Fprintf(&b, ":while ($synWanI < %d) do={\n", wanDHCPWaitSeconds)
	fmt.Fprintf(&b, "  :if ([:len [/ip dhcp-client find where interface=%s status=bound]] > 0) do={\n", wan)
	b.WriteString("    :set synWanBound true\n")
	fmt.Fprintf(&b, "    :set synWanI %d\n", wanDHCPWaitSeconds)
	b.WriteString("  } else={ :delay 1s; :set synWanI ($synWanI + 1) }\n")
	b.WriteString("}\n")
	b.WriteString(":if ($synWanBound) do={ :put \"SYNTROPY: WAN DHCP bound\" } else={ :log warning \"SYNTROPY: WAN DHCP not bound - continuing anyway\" }\n\n")

	if caURL := strings.TrimSpace(p.EdgeCACertURL); caURL != "" {
		b.WriteString("# Trust anchor (EN-01)\n")
		fmt.Fprintf(&b, ":do { /tool fetch url=\"%s\" mode=https check-certificate=no dst-path=\"syntropy-root.crt\" } on-error={ :log warning \"SYNTROPY: CA download failed\" }\n", caURL)
		b.WriteString(":do { /certificate import file-name=syntropy-root.crt name=syntropy-ca passphrase=\"\" } on-error={}\n\n")
	}

	writeStep(&b, "Creating WireGuard interface (device-generated keypair)")
	b.WriteString(":if ([:len [/interface wireguard find where name=wg-syntropy]] = 0) do={\n")
	b.WriteString("  :do { /interface wireguard add listen-port=13231 mtu=1420 name=wg-syntropy comment=syntropy-mgmt } on-error={ :log error \"SYNTROPY: could not add wg-syntropy\"; :error \"SYNTROPY: wireguard add failed\" }\n")
	b.WriteString("}\n")
	fmt.Fprintf(&b, ":global %s [/interface wireguard get [find name=wg-syntropy] public-key]\n", seedVarPubKey)
	fmt.Fprintf(&b, ":if ([:len $%s] = 0) do={ :log error \"SYNTROPY: could not read the WG public key\"; :error \"SYNTROPY: keypair unavailable\" }\n\n", seedVarPubKey)

	// Additive input accept so WAN-side WG handshake is not eaten by defconf
	// "drop all not coming from LAN". Do not wipe or replace defconf rules.
	fmt.Fprintf(&b, ":if ([:len [/ip firewall filter find where comment=syntropy-wg-listen]] = 0) do={\n")
	fmt.Fprintf(&b, "  :do { /ip firewall filter add chain=input action=accept protocol=udp dst-port=%s comment=syntropy-wg-listen place-before=[find where comment~\"drop all not coming from LAN\"] } on-error={\n", wgListen)
	fmt.Fprintf(&b, "    :do { /ip firewall filter add chain=input action=accept protocol=udp dst-port=%s comment=syntropy-wg-listen } on-error={ :log error \"SYNTROPY: could not add WG listen accept\" }\n", wgListen)
	b.WriteString("  }\n")
	b.WriteString("}\n\n")

	writeStep(&b, "Enrolling with Syntropy (single-use token)")
	fmt.Fprintf(&b, ":global %s \"%s\"\n", seedVarToken, escapeRSC(p.Issue.Token))
	fmt.Fprintf(&b, ":global %s \"%s\"\n", seedVarUUID, nasEsc)
	b.WriteString(":global " + seedVarBody + "\n")
	b.WriteString(":set " + seedVarBody + " \"\"\n")
	// Inventory for the stage-2 wizard: interface names/types, board, ROS, wifi.
	b.WriteString(":global synROSVer [/system resource get version]\n")
	b.WriteString(":do { :local synSp [:find $synROSVer \" \"]; :if ([:typeof $synSp] != \"nil\") do={ :set synROSVer [:pick $synROSVer 0 $synSp] } } on-error={}\n")
	b.WriteString(":global synIfaces; :set synIfaces \"\"\n")
	b.WriteString(":do { :foreach i in=[/interface find] do={ :local n [/interface get $i name]; :local typ \"\"; :do { :set typ [/interface get $i type] } on-error={}; :if ([:len $synIfaces] > 0) do={ :set synIfaces ($synIfaces . \",\") }; :if ([:len $typ] > 0) do={ :set synIfaces ($synIfaces . $n . \":\" . $typ) } else={ :set synIfaces ($synIfaces . $n) } } } on-error={}\n")
	b.WriteString(":global synWifi; :set synWifi \"no\"\n")
	b.WriteString(":do { :if ([:len [/interface wifi find]] > 0) do={ :set synWifi \"yes\" } } on-error={}\n")
	b.WriteString(":do { :if ([:len [/interface wireless find]] > 0) do={ :set synWifi \"yes\" } } on-error={}\n")
	fmt.Fprintf(&b, ":do { /tool fetch url=\"%s\" mode=%s%s http-method=post http-data=%s http-header-field=\"Content-Type: application/json\" dst-path=\"syn-enroll.res\" } on-error={ :log error \"SYNTROPY: enroll request failed - check WAN/DNS and re-run the install command\" }\n",
		enrollURL, enrollMode, certCheck, stage1EnrollJSONExpr())
	b.WriteString(":if ([:len [/file find where name=\"syn-enroll.res\"]] > 0) do={\n")
	fmt.Fprintf(&b, "  :set %s [/file get syn-enroll.res contents]\n", seedVarBody)
	b.WriteString("  :do { /file remove [find where name=\"syn-enroll.res\"] } on-error={}\n")
	b.WriteString("}\n")
	fmt.Fprintf(&b, ":global %s do={ :local body $1; :local key $2; :local pos [:find $body ($key . \"=\")]; :if ([:typeof $pos] = \"nil\") do={ :return \"\" }; :local rest [:pick $body ($pos + [:len $key] + 1) [:len $body]]; :local eol [:find $rest \"\\n\"]; :if ([:typeof $eol] = \"nil\") do={ :set eol [:len $rest] }; :if ($eol > 0) do={ :if ([:pick $rest ($eol - 1) $eol] = \"\\r\") do={ :set eol ($eol - 1) } }; :return [:pick $rest 0 $eol] }\n", seedFnField)
	b.WriteString(":if ([:len $" + seedVarBody + "] = 0) do={ :log error \"SYNTROPY: enrollment got no response\"; :error \"SYNTROPY: enrollment failed\" }\n")
	b.WriteString(":if ([:typeof [:find $" + seedVarBody + " \"error=ENROLL_REJECTED\"]] != \"nil\") do={ :log error \"SYNTROPY: enrollment rejected - reissue the paste in Admin\"; :error \"SYNTROPY: enrollment rejected\" }\n")
	for _, kv := range []struct{ varName, key string }{
		{seedVarTunnelIP, "tunnel_ip"},
		{seedVarSubnet, "tunnel_subnet"},
		{seedVarHubHost, "hub_endpoint_host"},
		{seedVarHubPort, "hub_endpoint_port"},
		{seedVarHubKey, "hub_pubkey"},
		{seedVarEdgeUser, "edge_user"},
		{seedVarEdgePass, "edge_password"},
		{seedVarHubErr, "hub_peer_error"},
	} {
		fmt.Fprintf(&b, ":global %s\n:set %s [$%s $%s \"%s\"]\n", kv.varName, kv.varName, seedFnField, seedVarBody, kv.key)
	}
	fmt.Fprintf(&b, ":if ([:len $%s] = 0) do={ :log error (\"SYNTROPY: enrollment rejected - \" . $%s); :error \"SYNTROPY: enrollment rejected\" }\n", seedVarTunnelIP, seedVarBody)
	fmt.Fprintf(&b, ":if ([:len $%s] > 0) do={ :log warning (\"SYNTROPY: hub peer registration failed: \" . $%s) }\n\n", seedVarHubErr, seedVarHubErr)

	fmt.Fprintf(&b, ":if ([:len $%s] > 0) do={\n", seedVarEdgePass)
	b.WriteString("  :do { /user group add name=syntropy-edge policy=read,write,api,test,reboot,!local,!telnet,!ssh,!ftp,!password,!web } on-error={}\n")
	fmt.Fprintf(&b, "  :do { /user add name=$%s password=$%s group=syntropy-edge comment=syntropy-metrics } on-error={\n", seedVarEdgeUser, seedVarEdgePass)
	fmt.Fprintf(&b, "    :do { /user set [find name=$%s] password=$%s } on-error={ :log error \"SYNTROPY: edge API user was not created\" }\n", seedVarEdgeUser, seedVarEdgePass)
	b.WriteString("  }\n")
	fmt.Fprintf(&b, "  :if ([:len $%s] > 0) do={\n", seedVarSubnet)
	fmt.Fprintf(&b, "    :do { /ip service set api disabled=no address=$%s } on-error={ :log warning \"SYNTROPY: could not scope the API service to the tunnel subnet\" }\n", seedVarSubnet)
	b.WriteString("  }\n")
	b.WriteString("  :put \"SYNTROPY: edge API user ready\"\n")
	b.WriteString("}\n\n")

	writeStep(&b, "Finalizing the management tunnel")
	b.WriteString(":do { /ip address remove [find interface=wg-syntropy comment=syntropy-mgmt] } on-error={}\n")
	fmt.Fprintf(&b, ":do { /ip address add address=$%s interface=wg-syntropy comment=syntropy-mgmt } on-error={}\n", seedVarTunnelIP)
	b.WriteString(":do { /interface wireguard peers remove [find interface=wg-syntropy comment=syntropy-hub] } on-error={}\n")
	fmt.Fprintf(&b, ":do { /interface wireguard peers add allowed-address=$%s endpoint-address=$%s endpoint-port=$%s interface=wg-syntropy public-key=$%s persistent-keepalive=%ds comment=syntropy-hub } on-error={ :log error \"SYNTROPY: hub peer add failed\" }\n",
		seedVarSubnet, seedVarHubHost, seedVarHubPort, seedVarHubKey, ka)
	b.WriteString(":do { /ip route remove [find comment=syntropy-mgmt-route] } on-error={}\n")
	fmt.Fprintf(&b, ":do { /ip route add dst-address=$%s gateway=wg-syntropy distance=1 comment=syntropy-mgmt-route } on-error={}\n", seedVarSubnet)
	// Let defconf "accept from LAN" cover API/Winbox over the tunnel without
	// wiping the factory filter or scoping MAC-Winbox.
	b.WriteString(":do { /interface list member add list=LAN interface=wg-syntropy comment=syntropy-wg-lan } on-error={}\n\n")

	writeStep(&b, "Waiting for hub handshake confirm (cancels rollback)")
	b.WriteString(":global synConfirmI; :set synConfirmI 0\n")
	fmt.Fprintf(&b, ":while ($synConfirmI < %d) do={\n", stage1ConfirmTries)
	b.WriteString("  :global synStage1OK\n")
	b.WriteString("  :do { /file remove [find where name=\"syn-confirm.res\"] } on-error={}\n")
	fmt.Fprintf(&b, "  :do { /tool fetch url=\"%s\" mode=%s%s dst-path=\"syn-confirm.res\" } on-error={}\n", confirmURL, confirmMode, confirmCheck)
	b.WriteString("  :if ([:len [/file find where name=\"syn-confirm.res\"]] > 0) do={\n")
	b.WriteString("    :global synConfirmBody; :set synConfirmBody [/file get syn-confirm.res contents]\n")
	b.WriteString("    :do { /file remove [find where name=\"syn-confirm.res\"] } on-error={}\n")
	b.WriteString("    :if ([:typeof [:find $synConfirmBody \"status=ok\"]] != \"nil\") do={\n")
	b.WriteString("      :set synStage1OK true\n")
	fmt.Fprintf(&b, "      :set synConfirmI %d\n", stage1ConfirmTries)
	b.WriteString("      :put \"SYNTROPY: hub confirmed the tunnel — rollback cancelled\"\n")
	b.WriteString("      :log info \"SYNTROPY: stage1 confirmed — rollback cancelled\"\n")
	b.WriteString("    }\n")
	b.WriteString("  }\n")
	b.WriteString("  :if ($synStage1OK != true) do={ :delay " + stage1ConfirmDelay + "; :set synConfirmI ($synConfirmI + 1) }\n")
	b.WriteString("}\n")
	b.WriteString(":if ($synStage1OK != true) do={ :log warning \"SYNTROPY: confirm not received before poll ended — the delay watchdog may still restore the backup\" }\n\n")

	fmt.Fprintf(&b, "/system identity set name=\"%s\"\n", nasEsc)
	writeMilestone(&b, "stage 1 complete — you can close this terminal; watch the portal for Connected, then Configuring")
	b.WriteString("# Factory LAN addressing and admin/MAC-Winbox are unchanged.\n")
	b.WriteString("# Stage 2 is applied over the tunnel by Syntropy; do not paste another script.\n")
	return b.String()
}

// stage1EnrollJSONExpr is the enroll POST body for the staged script. It
// extends seedEnrollJSONExpr with a nil-safe ROS version and the interface
// inventory / wireless flag the stage-2 wizard needs.
func stage1EnrollJSONExpr() string {
	bs := string(rune(92)) // backslash
	q := bs + `"`          // RouterOS escaped quote
	j := func(s string) string { return `"` + s + `"` }
	return "(" + j(`{`+q+`token`+q+`:`+q) + ` . $` + seedVarToken + ` . ` +
		j(q+`,`+q+`uuid`+q+`:`+q) + ` . $` + seedVarUUID + ` . ` +
		j(q+`,`+q+`pubkey`+q+`:`+q) + ` . $` + seedVarPubKey + ` . ` +
		j(q+`,`+q+`board`+q+`:`+q) + ` . [/system resource get board-name] . ` +
		j(q+`,`+q+`ros`+q+`:`+q) + ` . $synROSVer . ` +
		j(q+`,`+q+`interfaces`+q+`:`+q) + ` . $synIfaces . ` +
		j(q+`,`+q+`wireless`+q+`:`+q) + ` . $synWifi . ` +
		j(q+`}`) + ")"
}
