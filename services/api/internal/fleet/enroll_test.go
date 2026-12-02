package fleet

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// EN-14: the enroll response is flat key=value lines; empty optionals are
// omitted so the seed script's "global is empty" guards are meaningful.
func TestBuildEnrollResponse(t *testing.T) {
	full := buildEnrollResponse(enrollResponseData{
		TunnelIP: "10.0.0.7", TunnelSubnet: "10.0.0.0/24",
		HubEndpointHost: "hub.syntropy.io", HubEndpointPort: 51820,
		HubPubKey: "HUBKEY", HubCoaIP: "10.0.0.1",
		RadiusHost: "102.92.1.2", RadiusAuthPort: 1812, RadiusAcctPort: 1813,
		RadiusSecret: "sekret", EdgeUser: "syntropy-edge", EdgePassword: "pw1",
		MacAuthPassword: "mac1", AdminUser: "synops-abcd1234", AdminPassword: "adm1",
		SyslogHost: "10.0.0.1",
	})
	for _, want := range []string{
		"tunnel_ip=10.0.0.7", "tunnel_subnet=10.0.0.0/24",
		"hub_endpoint_host=hub.syntropy.io", "hub_endpoint_port=51820",
		"hub_pubkey=HUBKEY",
		"edge_user=syntropy-edge", "edge_password=pw1",
		"config_version=2",
	} {
		if !strings.Contains(full, want) {
			t.Errorf("enroll response missing %q", want)
		}
	}
	if strings.Contains(full, "hub_peer_error=") {
		t.Error("hub_peer_error must be omitted when empty")
	}
	for _, secret := range []string{
		"radius_secret=", "mac_auth_password=", "admin_password=",
		"admin_user=", "syslog_host=", "hub_coa_ip=", "radius_host=",
	} {
		if strings.Contains(full, secret) {
			t.Errorf("stage-1 enroll must not send %q (delivered in stage 2 over the tunnel)", secret)
		}
	}
	re := buildEnrollResponse(enrollResponseData{TunnelIP: "10.0.0.7", AdminUser: "synops-abcd1234", AdminPassword: "adm1", RadiusSecret: "sekret"})
	if strings.Contains(re, "admin_password=") || strings.Contains(re, "radius_secret=") {
		t.Error("lifeline enroll must omit admin_password and radius_secret even when present on the struct")
	}
	// Every line parses as key=value with no spaces in keys.
	for _, line := range strings.Split(strings.TrimRight(full, "\n"), "\n") {
		if !strings.Contains(line, "=") || strings.Contains(strings.SplitN(line, "=", 2)[0], " ") {
			t.Errorf("response line %q is not flat key=value", line)
		}
	}
}

func TestValidateEnrollPubkey(t *testing.T) {
	good := base64.StdEncoding.EncodeToString(make([]byte, 32))
	if err := validateEnrollPubkey(good); err != nil {
		t.Fatalf("valid 32-byte key rejected: %v", err)
	}
	for _, bad := range []string{
		"", "short", base64.StdEncoding.EncodeToString(make([]byte, 16)),
		base64.RawURLEncoding.EncodeToString(make([]byte, 32)) + "==!",
	} {
		if err := validateEnrollPubkey(bad); err == nil {
			t.Errorf("invalid pubkey %q accepted", bad)
		}
	}
}

func TestHashEnrollTokenDeterministic(t *testing.T) {
	a := hashEnrollToken("tok")
	if a != hashEnrollToken("tok") {
		t.Fatal("hash must be deterministic")
	}
	if a == hashEnrollToken("tok2") || strings.Contains(a, "tok") {
		t.Fatal("hash must differ per input and not leak the raw token")
	}
}

func TestEnrollTTLFromEnv(t *testing.T) {
	t.Setenv("SYNTROPY_ENROLL_TTL", "")
	if got := enrollTTLFromEnv(); got != defaultEnrollTTL {
		t.Fatalf("default TTL = %v", got)
	}
	t.Setenv("SYNTROPY_ENROLL_TTL", "30m")
	if got := enrollTTLFromEnv(); got != 30*time.Minute {
		t.Fatalf("30m TTL = %v", got)
	}
	t.Setenv("SYNTROPY_ENROLL_TTL", "bogus")
	if got := enrollTTLFromEnv(); got != defaultEnrollTTL {
		t.Fatalf("bogus TTL must fall back to default, got %v", got)
	}
	t.Setenv("SYNTROPY_ENROLL_TTL", "72h")
	if got := enrollTTLFromEnv(); got != defaultEnrollTTL {
		t.Fatalf("out-of-range TTL must fall back to default, got %v", got)
	}
}

func TestTelemetryStageAllowList(t *testing.T) {
	if got := telemetryStage(nil); got != nil {
		t.Fatal("nil stage → nil")
	}
	for _, ok := range []string{"seeding", "enrolled", "hardened", "managed"} {
		if got := telemetryStage(&ok); got == nil || *got != ok {
			t.Errorf("stage %q rejected", ok)
		}
	}
	for _, bad := range []string{"failed", "hacked", "ENROLLED", ""} {
		if got := telemetryStage(&bad); got != nil {
			t.Errorf("stage %q must map to nil, got %q", bad, *got)
		}
	}
}

// The seed-mode BootstrapResult must carry the enrollment bundle for the UI.
func TestBootstrapResultEnrollmentJSON(t *testing.T) {
	b, err := json.Marshal(BootstrapResult{Enrollment: &EnrollIssue{Token: "t", ExpiresAt: time.Now().Add(time.Minute)}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"enrollment":{"token":"t"`) {
		t.Fatalf("enrollment bundle not serialized: %s", b)
	}
	b2, _ := json.Marshal(BootstrapResult{})
	if strings.Contains(string(b2), "enrollment") {
		t.Fatal("enrollment must be omitempty for keyed bootstraps")
	}
}

func TestEnrollRadiusTargetTunnelUsesStandardPorts(t *testing.T) {
	h, a, c := enrollRadiusTarget("10.0.0.1", "192.168.1.177", 1822, 1823)
	if h != "10.0.0.1" || a != 1812 || c != 1813 {
		t.Fatalf("tunnel target = %s %d %d", h, a, c)
	}
	h, a, c = enrollRadiusTarget("", "192.168.1.177", 1822, 1823)
	if h != "192.168.1.177" || a != 1822 || c != 1823 {
		t.Fatalf("public target = %s %d %d", h, a, c)
	}
}

func TestApplyTierARadiusForcesTunnelPorts(t *testing.T) {
	p := BootstrapParams{RadiusSrcAddress: "10.0.0.4", WGHubAddress: "10.0.0.1/24", RadiusHost: "192.168.1.177", RadiusAuthPort: 1822, RadiusAcctPort: 1823}
	applyTierARadius(&p)
	if p.RadiusHost != "10.0.0.1" || p.RadiusAuthPort != 1812 || p.RadiusAcctPort != 1813 {
		t.Fatalf("got %s %d %d", p.RadiusHost, p.RadiusAuthPort, p.RadiusAcctPort)
	}
}

func TestParseEnrollInterfaces(t *testing.T) {
	items := parseEnrollInterfaces("ether1:ether,ether2:ether,wlan1:wlan,wg-syntropy:wg")
	if len(items) != 4 {
		t.Fatalf("got %d items", len(items))
	}
	if !items[0].IsWANCandidate || items[0].Name != "ether1" || items[0].Type != "ether" {
		t.Errorf("ether1: %+v", items[0])
	}
	if items[2].Type != "wlan" {
		t.Errorf("wlan1 type %q", items[2].Type)
	}
	// Junk and injection attempts are dropped.
	if got := parseEnrollInterfaces(`ether1,bad name,foo";drop`); len(got) != 1 || got[0].Name != "ether1" {
		t.Fatalf("sanitization failed: %+v", got)
	}
	if parseEnrollInterfaces("") != nil {
		t.Fatal("empty should be nil")
	}
}
