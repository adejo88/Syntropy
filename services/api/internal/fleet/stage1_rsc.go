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
	// The first confirm polls are fast so Connected shows within seconds of
	// the handshake; each fetch is capped so a dead hub does not stall a poll.
	stage1ConfirmFastTries     = 8
	stage1ConfirmFastDelay     = "2s"
	stage1ConfirmFetchDuration = "3s"
	stage1InterfaceWait        = 15
	BootstrapTokenTTL          = 30 * time.Minute
	ConfirmTokenTTL            = 2 * time.Hour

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
// needed, DHCP, binary backup, a delay-based undo timer, WireGuard + enroll,
// additive management accepts, and a poll of the confirm endpoint that
// cancels the undo once the hub has seen a handshake.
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
	b.WriteString("# Syntropy connect — RouterOS 7+ (lockout-safe management tunnel)\n")
	fmt.Fprintf(&b, "# identity=%s  api=%s  router=%s\n", p.NasIdentifier, apiFQDN, p.RouterID)
	fmt.Fprintf(&b, "# generated-at=%s\n", time.Now().UTC().Format(time.RFC3339))
	b.WriteString("# This script only does WAN DHCP, the WireGuard management tunnel, enroll, and\n")
	b.WriteString("# confirm. It does not move LAN ports, change the factory LAN address, disable\n")
	b.WriteString("# admin, or restrict MAC-Winbox / discovery. Guest, hotspot, and hardening are\n")
	b.WriteString("# applied later over the tunnel, after the hub sees a handshake.\n")
	b.WriteString("# A missing factory bridge/LAN (reset-configuration no-defaults=yes) is fine;\n")
	b.WriteString("# those steps are guarded. The backup/export are manual recovery files only\n")
	b.WriteString("# (an empty config on a wiped board). A missed confirm undoes only the\n")
	b.WriteString("# Syntropy tunnel objects by comment; WAN DHCP stays so a retry can run.\n")
	fmt.Fprintf(&b, "# Enrollment token expires %s (single-use).\n", p.Issue.ExpiresAt.UTC().Format(time.RFC3339))
	b.WriteString("# =============================================================================\n\n")

	writeMilestone(&b, "Starting Syntropy connect — management tunnel only")

	b.WriteString(":if ([:pick [/system resource get version] 0 1] != \"7\") do={\n")
	b.WriteString("  :put \"SYNTROPY: requires RouterOS 7.x - aborting, nothing was changed\"\n")
	b.WriteString("  :log error (\"SYNTROPY: connect requires RouterOS 7.x, found \" . [/system resource get version] . \" - aborted\")\n")
	b.WriteString("  :error \"SYNTROPY: requires RouterOS 7.x\"\n")
	b.WriteString("}\n\n")

	// Official boot-time advice: a script can start before all interfaces exist.
	b.WriteString("# Wait until interfaces appear (or 15s), then continue.\n")
	b.WriteString(":global synIfI; :set synIfI 0\n")
	fmt.Fprintf(&b, ":while ($synIfI < %d && [:len [/interface find]] < 2) do={\n", stage1InterfaceWait)
	b.WriteString("  :delay 1s\n")
	b.WriteString("  :set synIfI ($synIfI + 1)\n")
	b.WriteString("}\n\n")

	writeStep(&b, "Saving a binary backup (manual recovery file; empty config on a wiped board)")
	b.WriteString(":do { /system backup save name=syntropy-before-connect } on-error={ :log warning \"SYNTROPY: binary backup failed - continuing\" }\n")
	b.WriteString(":do { /export compact file=syntropy-before-connect } on-error={}\n\n")

	// In-boot undo timer: :execute + :delay, not start-time=startup+interval (H3).
	// Confirmation sets $synStage1OK and writes syntropy-connect-ok.txt. The
	// watchdog honours either signal. The file is the one that survives
	// :execute, which does not share the importer's globals on RouterOS 7.
	// A missed confirm removes only the comment-keyed tunnel objects this script adds:
	// "/system backup load" needs an interactive reboot prompt and fails when
	// run from a script, so it is never used. A newer paste bumps
	// $synConnectRun and an older timer stands down instead of tearing down the
	// newer run's tunnel.
	writeStep(&b, fmt.Sprintf("Arming the connect undo timer (%ds delay job)", watch))
	b.WriteString(":global synStage1OK\n")
	b.WriteString(":set synStage1OK false\n")
	b.WriteString(":global synConnectRun\n")
	b.WriteString(":if ([:typeof $synConnectRun] != \"num\") do={ :set synConnectRun 0 }\n")
	b.WriteString(":set synConnectRun ($synConnectRun + 1)\n")
	b.WriteString(":global synApiWasDisabled\n")
	b.WriteString(":set synApiWasDisabled false\n")
	b.WriteString(":do { :set synApiWasDisabled [/ip service get api disabled] } on-error={}\n")
	b.WriteString(":do { /file remove [find where name=\"syntropy-connect-ok.txt\"] } on-error={}\n")
	fmt.Fprintf(&b, ":do { :execute script={\n")
	b.WriteString("  :global synStage1OK\n")
	b.WriteString("  :global synConnectRun\n")
	b.WriteString("  :global synApiWasDisabled\n")
	b.WriteString("  :local synMyRun $synConnectRun\n")
	fmt.Fprintf(&b, "  :delay %ds\n", watch)
	b.WriteString("  :if ($synMyRun != $synConnectRun) do={ :log info \"SYNTROPY: a newer connect run owns the tunnel - this undo timer stands down\" } else={\n")
	b.WriteString("  :if ([:len [/file find where name=\"syntropy-connect-ok.txt\"]] = 0 && ([:typeof $synStage1OK] != \"boolean\" || $synStage1OK != true)) do={\n")
	b.WriteString("    :log error \"SYNTROPY: connect confirm missed - undoing connect changes\"\n")
	b.WriteString("    :do { /interface wireguard peers remove [find interface=wg-syntropy comment=syntropy-hub] } on-error={}\n")
	b.WriteString("    :do { /ip address remove [find interface=wg-syntropy comment=syntropy-mgmt] } on-error={}\n")
	b.WriteString("    :do { /ip route remove [find comment=syntropy-mgmt-route] } on-error={}\n")
	b.WriteString("    :do { /interface list member remove [find comment=syntropy-wg-lan] } on-error={}\n")
	b.WriteString("    :do { /ip firewall filter remove [find comment=syntropy-wg-listen] } on-error={}\n")
	b.WriteString("    :do { /user remove [find comment=syntropy-metrics] } on-error={}\n")
	b.WriteString("    :do { /user group remove [find name=syntropy-edge] } on-error={}\n")
	b.WriteString("    :do { /interface wireguard remove [find name=wg-syntropy] } on-error={}\n")
	b.WriteString("    :if ($synApiWasDisabled = true) do={ :do { /ip service disable api } on-error={} }\n")
	b.WriteString("    :log warning \"SYNTROPY: connect undone - WAN DHCP kept; fix the cause and paste a new Connect command\"\n")
	b.WriteString("  } else={ :log info \"SYNTROPY: connect confirm received - undo skipped\" }\n")
	b.WriteString("  }\n")
	b.WriteString("} file=syntropy-connect-watchdog.txt } on-error={ :log warning \"SYNTROPY: could not arm the undo timer\" }\n\n")

	b.WriteString(":global synStage1Result do={ :local stage $1; :do { /file remove [find name=syntropy-connect-result.txt] } on-error={}; :do { /file add type=file name=syntropy-connect-result.txt contents=(\"stage=\" . $stage . \"\\n\") } on-error={} }\n\n")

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
	fmt.Fprintf(&b, ":do { :if ([:len [/ip dns get servers]] = 0 && [:len [/ip dns get dynamic-servers]] = 0) do={ /ip dns set servers=%s,%s } } on-error={}\n\n", dns1, dns2)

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

	// The tunnel interface and its UDP accept exist before the DHCP wait, so a
	// slow lease does not delay them. An already-bound client exits on the first check.
	writeStep(&b, "Waiting for WAN DHCP (skipped when already bound)")
	b.WriteString(":global synWanBound; :set synWanBound false\n")
	b.WriteString(":global synWanI; :set synWanI 0\n")
	fmt.Fprintf(&b, ":while ($synWanI < %d) do={\n", wanDHCPWaitSeconds)
	fmt.Fprintf(&b, "  :if ([:len [/ip dhcp-client find where interface=%s status=bound]] > 0) do={\n", wan)
	b.WriteString("    :set synWanBound true\n")
	fmt.Fprintf(&b, "    :set synWanI %d\n", wanDHCPWaitSeconds)
	b.WriteString("  } else={ :delay 1s; :set synWanI ($synWanI + 1) }\n")
	b.WriteString("}\n")
	b.WriteString(":if ($synWanBound) do={ :put \"SYNTROPY: WAN DHCP bound\"; $synStage1Result \"wan_ready\" } else={ :log warning \"SYNTROPY: WAN DHCP not bound - continuing anyway\"; $synStage1Result \"wan_unbound\" }\n\n")

	if caURL := strings.TrimSpace(p.EdgeCACertURL); caURL != "" {
		b.WriteString("# Trust anchor (EN-01)\n")
		fmt.Fprintf(&b, ":do { /tool fetch url=\"%s\" mode=https check-certificate=no dst-path=\"syntropy-root.crt\" } on-error={ :log warning \"SYNTROPY: CA download failed\" }\n", caURL)
		b.WriteString(":do { /certificate import file-name=syntropy-root.crt name=syntropy-ca passphrase=\"\" } on-error={}\n\n")
	}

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
	fmt.Fprintf(&b, ":do { /tool fetch url=\"%s\" mode=%s%s http-method=post http-data=%s http-header-field=\"Content-Type: application/json\" dst-path=\"syntropy-enroll.txt\" } on-error={ :log error \"SYNTROPY: enroll request failed - check WAN/DNS and re-run the install command\" }\n",
		enrollURL, enrollMode, certCheck, stage1EnrollJSONExpr())
	b.WriteString(":if ([:len [/file find where name=\"syntropy-enroll.txt\"]] > 0) do={\n")
	fmt.Fprintf(&b, "  :set %s [/file get syntropy-enroll.txt contents]\n", seedVarBody)
	b.WriteString("  :do { /file remove [find where name=\"syntropy-enroll.txt\"] } on-error={}\n")
	b.WriteString("}\n")
	fmt.Fprintf(&b, ":global %s do={ :local body $1; :local key $2; :local pos [:find $body ($key . \"=\")]; :if ([:typeof $pos] = \"nil\") do={ :return \"\" }; :local rest [:pick $body ($pos + [:len $key] + 1) [:len $body]]; :local eol [:find $rest \"\\n\"]; :if ([:typeof $eol] = \"nil\") do={ :set eol [:len $rest] }; :if ($eol > 0) do={ :if ([:pick $rest ($eol - 1) $eol] = \"\\r\") do={ :set eol ($eol - 1) } }; :return [:pick $rest 0 $eol] }\n", seedFnField)
	b.WriteString(":if ([:len $" + seedVarBody + "] = 0) do={ :log error \"SYNTROPY: enrollment got no response\"; :error \"SYNTROPY: enrollment failed\" }\n")
	// Any error=CODE body is fatal (TOKEN_CONSUMED, HUB_PEER_FAILED, ...). The
	// script stops before it adds a peer or API user; the undo timer removes
	// the interface it already made. hub_peer_error= also matches "error=".
	fmt.Fprintf(&b, ":if ([:typeof [:find $%s \"error=\"]] != \"nil\") do={ :log error (\"SYNTROPY: enrollment refused - \" . $%s . \" - nothing else was changed; fix the cause in Admin and paste a new Connect command\"); :put (\"SYNTROPY: enrollment refused - \" . $%s); :error \"SYNTROPY: enrollment refused\" }\n", seedVarBody, seedVarBody, seedVarBody)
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
	fmt.Fprintf(&b, ":if ([:len $%s] > 0) do={ :log error (\"SYNTROPY: hub peer registration failed: \" . $%s); :error \"SYNTROPY: hub peer registration failed\" }\n", seedVarHubErr, seedVarHubErr)
	fmt.Fprintf(&b, ":if ([:len $%s] = 0 || [:len $%s] = 0 || [:len $%s] = 0 || [:len $%s] = 0) do={ :log error \"SYNTROPY: enrollment response is missing the hub endpoint, key, or subnet\"; :error \"SYNTROPY: enrollment response incomplete\" }\n", seedVarSubnet, seedVarHubHost, seedVarHubPort, seedVarHubKey)
	b.WriteString("$synStage1Result \"enrolled\"\n\n")

	writeStep(&b, "Adding the hub peer, tunnel address, and management route")
	b.WriteString(":do { /ip address remove [find interface=wg-syntropy comment=syntropy-mgmt] } on-error={}\n")
	fmt.Fprintf(&b, ":do { /ip address add address=$%s interface=wg-syntropy comment=syntropy-mgmt } on-error={ :log error \"SYNTROPY: tunnel address add failed\"; :error \"SYNTROPY: tunnel address add failed\" }\n", seedVarTunnelIP)
	b.WriteString(":do { /interface wireguard peers remove [find interface=wg-syntropy comment=syntropy-hub] } on-error={}\n")
	fmt.Fprintf(&b, ":do { /interface wireguard peers add allowed-address=$%s endpoint-address=$%s endpoint-port=$%s interface=wg-syntropy public-key=$%s persistent-keepalive=%ds comment=syntropy-hub } on-error={ :log error \"SYNTROPY: hub peer add failed\"; :error \"SYNTROPY: hub peer add failed\" }\n",
		seedVarSubnet, seedVarHubHost, seedVarHubPort, seedVarHubKey, ka)
	b.WriteString(":do { /ip route remove [find comment=syntropy-mgmt-route] } on-error={}\n")
	fmt.Fprintf(&b, ":do { /ip route add dst-address=$%s gateway=wg-syntropy distance=1 comment=syntropy-mgmt-route } on-error={}\n", seedVarSubnet)
	// Let defconf "accept from LAN" cover API/Winbox over the tunnel without
	// wiping the factory filter or scoping MAC-Winbox.
	b.WriteString(":do { /interface list member add list=LAN interface=wg-syntropy comment=syntropy-wg-lan } on-error={}\n\n")

	fmt.Fprintf(&b, ":if ([:len $%s] > 0) do={\n", seedVarEdgePass)
	// password+sensitive: the Configuration push writes the RADIUS secret
	// through this login; without them RouterOS answers "not enough
	// permissions (9)". Matches hub-agent edgeGroupPolicy.
	b.WriteString("  :do { /user group add name=syntropy-edge policy=" + stage1EdgeGroupPolicy + " } on-error={}\n")
	b.WriteString("  :do { /user group set [find name=syntropy-edge] policy=" + stage1EdgeGroupPolicy + " } on-error={}\n")
	fmt.Fprintf(&b, "  :do { /user add name=$%s password=$%s group=syntropy-edge comment=syntropy-metrics } on-error={\n", seedVarEdgeUser, seedVarEdgePass)
	fmt.Fprintf(&b, "    :do { /user set [find name=$%s] password=$%s } on-error={ :log error \"SYNTROPY: edge API user was not created\" }\n", seedVarEdgeUser, seedVarEdgePass)
	b.WriteString("  }\n")
	fmt.Fprintf(&b, "  :if ([:len $%s] > 0) do={\n", seedVarSubnet)
	// "api" is the static item name (documented form). From 7.24 /ip service
	// also lists dynamic and connection rows, so [find name=api] could pick
	// rows that cannot be set. address= stays a deprecated alias in 7.24.
	// Enable first, scope second: ROS 7.24 renamed address= to available-from=
	// and a single combined set left the API disabled when the name failed.
	b.WriteString("    :do { /ip service set api disabled=no } on-error={ :log error \"SYNTROPY: could not enable the API service - Configuration cannot be delivered\" }\n")
	fmt.Fprintf(&b, "    :do { /ip service set api address=$%s } on-error={ :do { /ip service set api available-from=$%s } on-error={ :log warning \"SYNTROPY: could not scope the API service to the tunnel subnet\" } }\n", seedVarSubnet, seedVarSubnet)
	b.WriteString("  }\n")
	b.WriteString("  :put \"SYNTROPY: edge API user ready\"\n")
	b.WriteString("  $synStage1Result \"api_ready\"\n")
	b.WriteString("}\n\n")

	writeStep(&b, "Waiting for hub handshake confirm (cancels the undo timer)")
	b.WriteString(":global synConfirmI; :set synConfirmI 0\n")
	fmt.Fprintf(&b, ":while ($synConfirmI < %d) do={\n", stage1ConfirmTries)
	b.WriteString("  :global synStage1OK\n")
	b.WriteString("  :global synConfirmI\n")
	b.WriteString("  :do { /file remove [find where name=\"syntropy-confirm.txt\"] } on-error={}\n")
	fmt.Fprintf(&b, "  :do { /tool fetch url=\"%s\" mode=%s%s dst-path=\"syntropy-confirm.txt\" duration=%s } on-error={ :log warning \"SYNTROPY: confirm fetch failed\" }\n", confirmURL, confirmMode, confirmCheck, stage1ConfirmFetchDuration)
	b.WriteString("  :if ([:len [/file find where name=\"syntropy-confirm.txt\"]] > 0) do={\n")
	b.WriteString("    :global synConfirmBody\n")
	b.WriteString("    :set synConfirmBody [/file get syntropy-confirm.txt contents]\n")
	b.WriteString("    :do { /file remove [find where name=\"syntropy-confirm.txt\"] } on-error={}\n")
	// The body is "status=ok\n". Match the prefix with :pick. :find's start
	// argument is documented as start+1, and a hit at index 0 is easy to miss.
	b.WriteString("    :if ([:pick $synConfirmBody 0 9] = \"status=ok\") do={\n")
	b.WriteString("      :global synStage1OK\n")
	b.WriteString("      :set synStage1OK true\n")
	b.WriteString("      :global synConfirmI\n")
	fmt.Fprintf(&b, "      :set synConfirmI %d\n", stage1ConfirmTries)
	b.WriteString("      :do { /file remove [find where name=\"syntropy-connect-ok.txt\"] } on-error={}\n")
	b.WriteString("      :do { /file add type=file name=syntropy-connect-ok.txt contents=\"ok\\n\" } on-error={}\n")
	b.WriteString("      :put \"SYNTROPY: hub confirmed the tunnel — undo cancelled\"\n")
	b.WriteString("      $synStage1Result \"connected\"\n")
	b.WriteString("      :log info \"SYNTROPY: connect confirmed — undo cancelled\"\n")
	b.WriteString("    } else={ :log info (\"SYNTROPY: confirm not ready - \" . [:pick $synConfirmBody 0 40]) }\n")
	b.WriteString("  }\n")
	// Up to stage1ConfirmFastTries polls 2s apart, then the slow tail at 15s.
	// Redeclare the counter inside the branch: a :set of a name that this
	// nested block does not see aborts the import after the first poll.
	fmt.Fprintf(&b, "  :if ($synStage1OK != true) do={\n")
	b.WriteString("    :global synConfirmI\n")
	fmt.Fprintf(&b, "    :if ($synConfirmI < %d) do={ :delay %s } else={ :delay %s }\n", stage1ConfirmFastTries, stage1ConfirmFastDelay, stage1ConfirmDelay)
	b.WriteString("    :set synConfirmI ($synConfirmI + 1)\n")
	b.WriteString("  }\n")
	b.WriteString("}\n")
	b.WriteString(":if ($synStage1OK != true) do={ :log warning \"SYNTROPY: confirm not received before poll ended — the undo timer will remove the tunnel objects\"; $synStage1Result \"confirm_pending\" }\n\n")

	fmt.Fprintf(&b, "/system identity set name=\"%s\"\n", nasEsc)
	writeMilestone(&b, "Connect complete — you can close this terminal; watch the portal for Connected, then Configuring")
	b.WriteString("# Factory LAN addressing and admin/MAC-Winbox are unchanged.\n")
	b.WriteString("# Configuration is applied over the tunnel by Syntropy; do not paste another script.\n")
	return b.String()
}

// stage1EnrollJSONExpr is the enroll POST body for the staged script. It
// extends seedEnrollJSONExpr with a nil-safe ROS version and the interface
// inventory / wireless flag the stage-2 wizard needs.
// stage1EdgeGroupPolicy is the syntropy-edge API group. Keep in sync with
// hub-agent ros.edgeGroupPolicy.
const stage1EdgeGroupPolicy = "read,write,api,test,reboot,password,sensitive,policy,!local,!telnet,!ssh,!ftp,!web"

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
