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
		"hub_pubkey=HUBKEY", "hub_coa_ip=10.0.0.1",
		"radius_host=102.92.1.2", "radius_auth_port=1812", "radius_acct_port=1813",
		"radius_secret=sekret", "edge_user=syntropy-edge", "edge_password=pw1",
		"mac_auth_password=mac1", "admin_user=synops-abcd1234", "admin_password=adm1",
		"syslog_host=10.0.0.1", "config_version=1",
	} {
		if !strings.Contains(full, want) {
			t.Errorf("enroll response missing %q", want)
		}
	}
	if strings.Contains(full, "hub_peer_error=") {
		t.Error("hub_peer_error must be omitted when empty")
	}
	// Deliver-once: the admin password line disappears once delivered before.
	re := buildEnrollResponse(enrollResponseData{TunnelIP: "10.0.0.7", AdminUser: "synops-abcd1234"})
	if strings.Contains(re, "admin_password=") {
		t.Error("RB-08 deliver-once: admin_password must not ride a re-enroll")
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
