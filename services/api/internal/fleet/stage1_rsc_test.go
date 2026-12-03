package fleet

import (
	"strings"
	"testing"
	"time"
)

func testStage1Params() Stage1Params {
	return Stage1Params{
		BootstrapParams: BootstrapParams{
			NasIdentifier: "syn-abc123abcde",
			PortalSlug:    "demo-gate",
			RouterID:      "11111111-1111-1111-1111-111111111111",
			Mode:          BootstrapModeSeed,
			WGEndpoint:    "hub.example.com:51820",
			PortalHost:    "app.example.com",
			APIHost:       "https://api.example.com",
			WANInterface:  "ether1",
		},
		Issue: EnrollIssue{
			Token:     "enroll-test-token",
			ExpiresAt: time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC),
		},
		EnrollURL:  "https://api.example.com/v1/edge/enroll",
		ConfirmURL: "https://api.example.com/v1/bootstrap/confirm-test-token/confirm",
		WatchdogS:  720,
	}
}

func TestRenderStage1RSCContract(t *testing.T) {
	rsc := RenderStage1RSC(testStage1Params())
	if len(rsc) > 20_000 {
		t.Fatalf("stage-1 script is too large (%d bytes) — keep it well under the 64kB :execute cap even though we import from a file", len(rsc))
	}
	for _, want := range []string{
		"Syntropy connect",
		"/system backup save name=syntropy-before-connect",
		"/export compact file=syntropy-before-connect",
		"connect confirm missed - undoing connect changes",
		"/interface wireguard peers remove [find interface=wg-syntropy comment=syntropy-hub]",
		"/ip firewall filter remove [find comment=syntropy-wg-listen]",
		"/interface list member remove [find comment=syntropy-wg-lan]",
		"/user remove [find comment=syntropy-metrics]",
		"/user group remove [find name=syntropy-edge]",
		"/interface wireguard remove [find name=wg-syntropy]",
		":if ($synApiWasDisabled = true) do={ :do { /ip service disable api } on-error={} }",
		":local synMyRun $synConnectRun",
		":if ($synMyRun != $synConnectRun) do={",
		"file=syntropy-connect-watchdog.txt",
		":execute script={",
		":delay 720s",
		":global synStage1OK",
		":if ([:len [/interface bridge port find where interface=ether1]] > 0) do={ /interface bridge port remove [find where interface=ether1] }",
		"empty config",
		"/ip dhcp-client add interface=ether1",
		"/interface wireguard add listen-port=13231",
		`/v1/edge/enroll`,
		"/v1/bootstrap/confirm-test-token/confirm",
		"/v1/edge/enroll",
		`[:typeof [:find $` + seedVarBody + ` "error="]] != "nil"`,
		`:error "SYNTROPY: enrollment refused"`,
		`:error "SYNTROPY: hub peer add failed"`,
		`:error "SYNTROPY: tunnel address add failed"`,
		`:error "SYNTROPY: enrollment response incomplete"`,
		`[:pick $synConfirmBody 0 9] = "status=ok"`,
		":global synStage1OK\n      :set synStage1OK true",
		"/file add type=file name=syntropy-connect-ok.txt contents=\"ok\\n\"",
		"[:len [/file find where name=\"syntropy-connect-ok.txt\"]] = 0",
		"/file remove [find where name=\"syntropy-connect-ok.txt\"]",
		":if ([:len [/ip dns get servers]] = 0 && [:len [/ip dns get dynamic-servers]] = 0) do={ /ip dns set servers=",
		"/ip service set api disabled=no",
		"/ip service set api address=$" + seedVarSubnet,
		"/ip service set api available-from=$" + seedVarSubnet,
		"policy=read,write,api,test,reboot,password,sensitive,policy,!local,!telnet,!ssh,!ftp,!web",
		"/user group set [find name=syntropy-edge] policy=",
		"you can close this terminal; watch the portal",
		"syntropy-connect-result.txt",
		"$synStage1Result \"enrolled\"",
		"$synStage1Result \"api_ready\"",
		"$synStage1Result \"connected\"",
		"$synIfaces",
		"$synWifi",
		"syntropy-wg-listen",
		"dst-port=13231",
		"list=LAN interface=wg-syntropy",
		"enroll-test-token",
	} {
		if !strings.Contains(rsc, want) {
			t.Errorf("stage-1 script missing %q", want)
		}
	}
	for _, forbid := range []string{
		"start-time=startup",
		"interval=90s",
		"192.168.88.1",
		"bridge-syntropy-mgmt",
		"mac-winbox",
		"mac-server",
		"neighbor/discovery",
		"disabled=yes",
		"/user set [find name=admin]",
		"syntropy-input-final-drop",
		"allow-remote-requests=yes",
		"ether3",
		"ether4",
		"sfp1",
		"bridge-syntropy-hs",
		"/ip hotspot",
		"/radius incoming",
		"radius_secret",
		"admin_password",
		"mac_auth_password",
		"leave this session open",
		"pre-syntropy-stage1",
		"syntropy-stage1-watchdog.txt",
		"v11-stage1",
		"[:find $" + seedVarBody + " \"error=ENROLL_REJECTED\"] >= 0",
		"/system backup load",
		"!password",
		"api disabled=no address=",
		"may still restore the backup",
		`[:find $synConfirmBody "status=ok"] >= 0`,
		`[:typeof [:find $synConfirmBody "status=ok"]] != "nil"`,
	} {
		if strings.Contains(rsc, forbid) {
			t.Errorf("stage-1 script must not contain %q", forbid)
		}
	}
}

func TestConnectScriptReachesThePeerBeforeTheAPIUser(t *testing.T) {
	rsc := RenderStage1RSC(testStage1Params())
	order := []string{
		"/system backup save name=syntropy-before-connect",
		"/interface wireguard add listen-port=13231 mtu=1420 name=wg-syntropy",
		"dst-port=13231 comment=syntropy-wg-listen place-before=",
		":while ($synWanI < 40) do={",
		"/v1/edge/enroll",
		"/interface wireguard peers add ",
		"/user group add name=syntropy-edge",
		"dst-path=\"syntropy-confirm.txt\"",
		"duration=3s",
		":delay 2s",
	}
	pos := -1
	for _, needle := range order {
		at := strings.Index(rsc, needle)
		if at < 0 {
			t.Fatalf("connect script missing %q", needle)
		}
		if at <= pos {
			t.Fatalf("%q must appear after the previous milestone", needle)
		}
		pos = at
	}
	if strings.Contains(rsc, "v11-stage1") || strings.Contains(rsc, "stage 1") || strings.Contains(rsc, "stage1") {
		t.Fatal("operator-facing script text must say Connect, not stage 1")
	}
	if !strings.Contains(rsc, "Syntropy connect") {
		t.Fatal("script header must say Syntropy connect")
	}
	if strings.Contains(rsc, "syn-confirm.res") || strings.Contains(rsc, "syn-enroll.res") {
		t.Fatal("fetch files must be syntropy-enroll.txt and syntropy-confirm.txt")
	}
}

func TestStagedPasteCommandIsOneDetachedLine(t *testing.T) {
	cmd := StagedPasteCommand("https://api.example.com/v1/bootstrap/tok/rsc", "syntropy-connect.rsc", true)
	if strings.Contains(cmd, "\n") {
		t.Fatal("paste must be a single line")
	}
	if len(cmd) > 4096 {
		t.Fatalf("paste is %d bytes; keep it within Winbox terminal limits", len(cmd))
	}
	for _, want := range []string{
		`/tool fetch url="https://api.example.com/v1/bootstrap/tok/rsc"`,
		"mode=https",
		":execute script={ /import file-name=syntropy-connect.rsc }",
		// Guarded, idempotent WAN bring-up for wiped (no-defaults) boards.
		":if ([:len [/interface bridge port find where interface=ether1]] > 0) do={ /interface bridge port remove [find where interface=ether1] }",
		":if ([:len [/ip dhcp-client find where interface=ether1]] = 0) do={",
		"/ip dhcp-client add interface=ether1 disabled=no add-default-route=yes use-peer-dns=yes",
		"/ip dhcp-client enable [find where interface=ether1 disabled=yes]",
		":if ([:len [/ip dns get servers]] = 0 && [:len [/ip dns get dynamic-servers]] = 0) do={ /ip dns set servers=1.1.1.1,8.8.8.8 }",
		"/ip dhcp-client find where interface=ether1 status=bound",
		":while ($synPasteI < 30) do={",
		`:resolve "api.example.com"`,
	} {
		if !strings.Contains(cmd, want) {
			t.Errorf("paste missing %q\n%s", want, cmd)
		}
	}
	if strings.Contains(cmd, "check-certificate=no") {
		t.Fatal("public FQDN must validate TLS")
	}
	for _, forbid := range []string{
		"allow-remote-requests",
		"/ip dhcp-client remove",
		"192.168.88.1",
		"mac-winbox",
		"mac-server",
		"/user set [find name=admin]",
	} {
		if strings.Contains(cmd, forbid) {
			t.Errorf("paste must not contain %q", forbid)
		}
	}
	lab := StagedPasteCommand("https://127.0.0.1/v1/bootstrap/tok/rsc", "", true)
	if !strings.Contains(lab, "check-certificate=no") {
		t.Fatal("raw-IP lab host must keep check-certificate=no")
	}
	if !strings.Contains(lab, "dst-path=syntropy-connect.rsc") {
		t.Fatal("empty dstFile must default to syntropy-connect.rsc")
	}
	if strings.Contains(lab, ":resolve") {
		t.Fatal("raw-IP lab host must not :resolve the API address")
	}
	if strings.Contains(lab, "\n") || len(lab) > 4096 {
		t.Fatalf("lab paste must stay one line within terminal limits (%d bytes)", len(lab))
	}
}

func TestHashBootstrapTokenDoesNotLeakRaw(t *testing.T) {
	h := hashBootstrapToken("visible-token")
	if len(h) != 32 {
		t.Fatalf("sha256 length %d", len(h))
	}
	if string(h) == "visible-token" || strings.Contains(string(h), "visible") {
		t.Fatal("hash leaked the raw token")
	}
	h2 := hashBootstrapToken("visible-token")
	if string(h) != string(h2) {
		t.Fatal("hash must be deterministic")
	}
}
