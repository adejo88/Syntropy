package fleet

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"net"
	"regexp"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/kms"
)

func enrollField(body, key string) string {
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, key+"=") {
			return strings.TrimPrefix(line, key+"=")
		}
	}
	return ""
}

// TestConnectAndConfigurationSimulation drives the whole staged flow against
// a fake hub-agent and a fake RouterOS: issue the Connect script, a failed
// hub registration that must leave the token usable, the retry, confirm,
// Configuration apply to Ready, an idempotent re-apply, and two honest
// failures (a RouterOS trap and a hub that drops ops).
func TestConnectAndConfigurationSimulation(t *testing.T) {
	pool := nasTestPool(t)
	ctx := context.Background()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	provider, err := kms.NewLocalProvider(bytesRepeat(0x07, 32), "test-key", 1)
	if err != nil {
		t.Fatal(err)
	}
	orgID, siteID, routerID := uuid.New(), uuid.New(), uuid.New()
	if routerID.String() == liveRouterID || orgID.String() == liveOrgID {
		t.Fatal("fixture collided with the live router/org")
	}
	peerIP := fmt.Sprintf("10.0.0.%d", 150+rand.Intn(100))
	exec(`DELETE FROM wg_peers WHERE host(allowed_ip) = $1`, peerIP)
	exec(`UPDATE routers SET wg_allowed_ip = NULL WHERE host(wg_allowed_ip) = $1`, peerIP)
	exec(`INSERT INTO organizations (id, name) VALUES ($1, 'Sim ISP')`, orgID)
	sealOrgRadius(t, pool, provider, orgID, bytesRepeat(0x41, 32))
	exec(`INSERT INTO sites (id, org_id, name) VALUES ($1, $2, 'Sim Site')`, siteID, orgID)
	nas := testNAS(routerID)
	exec(`INSERT INTO routers (id, org_id, site_id, name, portal_slug, nas_identifier, wg_allowed_ip)
		VALUES ($1, $2, $3, 'SPARE', $4, $5, $6)`, routerID, orgID, siteID, "sim-"+strings.ReplaceAll(routerID.String()[:8], "-", ""), nas, peerIP)

	hubKey := base64.StdEncoding.EncodeToString(bytesRepeat(0x11, 32))
	hub := newFakeHub(t, hubKey)
	s := NewService(pool, provider, hub.client(), "10.0.0.1", "192.168.1.177:51820", hubKey, "http://app.localhost", "http://192.168.1.177").
		WithRadiusSecret("platform-secret-fixture").
		WithWGSubnet("10.0.0.0/24").
		WithWGHubAddress("10.0.0.1")
	if err := s.EnsurePlatformNAS(ctx); err != nil {
		t.Fatal(err)
	}

	actor := uuid.New()
	exec(`INSERT INTO users (id, email, password_hash) VALUES ($1, $2, 'x')`, actor, "sim-"+actor.String()+"@example.test")

	// 1. Issue the Connect script exactly as the API does.
	res, err := s.bootstrapSeed(ctx, orgID, routerID, actor, BootstrapOptions{Mode: BootstrapModeSeed, WANInterface: "ether1"})
	if err != nil {
		t.Fatalf("issue connect: %v", err)
	}
	if res.Enrollment == nil || res.Enrollment.Token == "" {
		t.Fatal("no enrollment token")
	}
	if len(res.Warnings) > 0 && strings.Contains(strings.Join(res.Warnings, " "), "Zero-touch link unavailable") {
		t.Fatalf("connect artifact not stored: %v", res.Warnings)
	}
	rsc := res.RSC
	for _, want := range []string{"http://192.168.1.177/v1/edge/enroll", "mode=http", `"error="`, "undoing connect changes", "sensitive"} {
		if !strings.Contains(rsc, want) {
			t.Fatalf("connect script missing %q", want)
		}
	}
	if strings.Contains(rsc, "/system backup load") {
		t.Fatal("connect script still loads a backup")
	}
	m := regexp.MustCompile(`/v1/bootstrap/([A-Za-z0-9_-]+)/confirm`).FindStringSubmatch(rsc)
	if m == nil {
		t.Fatal("confirm URL not in script")
	}
	confirmToken := m[1]
	routerPub := enrollPubKey(t)
	req := EnrollRequest{Token: res.Enrollment.Token, UUID: nas, PubKey: routerPub, Board: "hAP ax2", ROMS: "7.20.6", Interfaces: "ether1:ether,ether2:ether,ether3:ether,ether4:ether,ether5:ether", Wireless: "no"}

	// 2. Hub down: enroll must refuse loudly and leave the token unused.
	hub.failPeers = true
	_, err = s.EnrollEdge(ctx, req)
	var rej EnrollRejection
	if !errors.As(err, &rej) || rej.Reason != "HUB_PEER_FAILED" {
		t.Fatalf("hub failure: want HUB_PEER_FAILED, got %v", err)
	}
	var consumed bool
	if err := pool.QueryRow(ctx, `SELECT consumed_at IS NOT NULL FROM enrollment_tokens WHERE token_hash = $1`, hashEnrollToken(req.Token)).Scan(&consumed); err != nil {
		t.Fatal(err)
	}
	if consumed {
		t.Fatal("hub failure consumed the token; a re-paste could not recover")
	}
	var peers int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM wg_peers WHERE router_id = $1`, routerID).Scan(&peers)
	if peers != 0 {
		t.Fatal("hub failure left a wg_peers row")
	}

	// 2b. Stale hub key: refused before anything is written.
	hub.failPeers = false
	hub.hubKey = base64.StdEncoding.EncodeToString(bytesRepeat(0x22, 32))
	if _, err = s.EnrollEdge(ctx, req); !errors.As(err, &rej) || rej.Reason != "HUB_KEY_INVALID" {
		t.Fatalf("stale hub key: want HUB_KEY_INVALID, got %v", err)
	}
	hub.hubKey = hubKey

	// 3. Retry with the same token succeeds; the wire values must agree
	// with what the hub registered.
	body, err := s.EnrollEdge(ctx, req)
	if err != nil {
		t.Fatalf("retry enroll: %v", err)
	}
	if strings.Contains(body, "error=") {
		t.Fatalf("successful enroll carried an error line: %s", body)
	}
	tunnelIP, subnet := enrollField(body, "tunnel_ip"), enrollField(body, "tunnel_subnet")
	if tunnelIP != peerIP {
		t.Fatalf("tunnel_ip %q, want %q", tunnelIP, peerIP)
	}
	_, cidr, err := net.ParseCIDR(subnet)
	if err != nil || !cidr.Contains(net.ParseIP(tunnelIP)) || !cidr.Contains(net.ParseIP("10.0.0.1")) {
		t.Fatalf("tunnel_subnet %q must hold the router and the hub address", subnet)
	}
	if enrollField(body, "hub_pubkey") != hubKey {
		t.Fatal("hub_pubkey does not match the live hub key")
	}
	if enrollField(body, "hub_endpoint_host") != "192.168.1.177" || enrollField(body, "hub_endpoint_port") != "51820" {
		t.Fatalf("hub endpoint %s:%s", enrollField(body, "hub_endpoint_host"), enrollField(body, "hub_endpoint_port"))
	}
	reg, ok := hub.peers[routerPub]
	if !ok {
		t.Fatal("hub never registered the router key")
	}
	if reg["allowed_ip"] != peerIP+"/32" || fmt.Sprint(reg["persistent_keepalive"]) != "25" {
		t.Fatalf("hub peer = %v", reg)
	}
	edgeUser, edgePass := enrollField(body, "edge_user"), enrollField(body, "edge_password")
	if edgeUser == "" || edgePass == "" {
		t.Fatal("enroll did not deliver the edge API login")
	}
	if _, err := s.EnrollEdge(ctx, req); !errors.As(err, &rej) || rej.Reason != "TOKEN_CONSUMED" {
		t.Fatalf("token reuse: want TOKEN_CONSUMED, got %v", err)
	}
	// What the Connect script leaves on the router.
	hub.router = &fakeRouter{user: edgeUser, pass: edgePass, groupPolicy: stage1EdgeGroupPolicy, rows: map[string][]fakeRow{
		"/interface/bridge":      {{"name": "bridge"}},
		"/interface/bridge/port": {{"bridge": "bridge", "interface": "ether2"}, {"bridge": "bridge", "interface": "ether3"}, {"bridge": "bridge", "interface": "ether4"}},
		"/interface/list":        {{"name": "WAN"}, {"name": "LAN"}},
		"/interface/list/member": {{"list": "LAN", "interface": "wg-syntropy", "comment": "syntropy-wg-lan"}},
	}}

	// 4. Confirm: wait before a handshake, ok after.
	if c, err := s.ConfirmStage1(ctx, confirmToken); err != nil || c.Status != "wait" {
		t.Fatalf("confirm before handshake = %+v %v", c, err)
	}
	hub.handshake = true
	if c, err := s.ConfirmStage1(ctx, confirmToken); err != nil || c.Status != "ok" {
		t.Fatalf("confirm after handshake = %+v %v", c, err)
	}
	status := func() (string, string) {
		var st, detail string
		if err := pool.QueryRow(ctx, `SELECT COALESCE(provision_status,''), COALESCE(stage_detail,'') FROM routers WHERE id = $1`, routerID).Scan(&st, &detail); err != nil {
			t.Fatal(err)
		}
		return st, detail
	}
	if st, _ := status(); st != ProvisionStatusConnected {
		t.Fatalf("after confirm status = %q", st)
	}

	// 5. Configuration: hotspot on ether3/ether4, static WAN, NTP.
	spec := Stage2Spec{
		WANInterface: "ether1", WANType: WANTypeStatic, WANAddress: "203.0.113.10/24", WANGateway: "203.0.113.1",
		Identity: "syn-spare", Timezone: "Africa/Lagos", NTPServers: "pool.ntp.org",
		Services: []Stage2Service{{
			Mode: ServiceModeHotspot, Enabled: true, Interfaces: []string{"ether3", "ether4"},
			GatewayCIDR: "10.20.0.1/24", PoolRanges: "10.20.0.10-10.20.0.250", DNSName: "login.hotspot",
		}},
	}
	raw, _ := json.Marshal(spec)
	exec(`UPDATE routers SET stage2_spec = $2::jsonb, stage2_cursor = 0 WHERE id = $1`, routerID, raw)
	if err := s.ApplyStage2(ctx, orgID, routerID); err != nil {
		t.Fatalf("Configuration apply: %v", err)
	}
	if st, detail := status(); st != ProvisionStatusReady {
		t.Fatalf("after apply status = %q (%s)", st, detail)
	}
	for _, c := range hub.execs {
		if len(c.Ops) == 1 && c.Ops[0].Action == OpActionDisableFactoryAdmin {
			// Best-effort, by design logs in as the named admin (C4).
			continue
		}
		if c.PeerIP != peerIP || c.User != edgeUser || c.Pass != edgePass {
			t.Fatalf("push went to %s as %s, want %s as the enrolled edge user", c.PeerIP, c.User, peerIP)
		}
	}
	rt := hub.router
	has := func(menu, key, val string) bool {
		for _, r := range rt.rows[menu] {
			if r[key] == val {
				return true
			}
		}
		return false
	}
	for _, chk := range [][3]string{
		{"/radius", "comment", "syntropy-radius"},
		{"/system/ntp/client/servers", "address", "pool.ntp.org"},
		{"/ip/route", "comment", "syntropy-wan-default"},
		{"/interface/list", "name", "MGMT"},
		{"/interface/list/member", "comment", "syntropy-mgmt-wg"},
		{"/interface/bridge", "name", "bridge-syntropy-hs"},
	} {
		if !has(chk[0], chk[1], chk[2]) {
			t.Errorf("router is missing %s %s=%s after Configuration", chk[0], chk[1], chk[2])
		}
	}
	for _, r := range rt.rows["/ip/hotspot/profile"] {
		if r["login-by"] != "" && !strings.Contains(r["login-by"], "http-pap") {
			t.Errorf("hotspot profile login-by = %q, want http-pap", r["login-by"])
		}
	}
	if d := rt.duplicateComments(); len(d) > 0 {
		t.Fatalf("first apply duplicated rows: %v", d)
	}
	firstCount := rt.count()

	// 6. Re-apply from the top must converge, not stack duplicates.
	exec(`UPDATE routers SET provision_status = 'failed', stage2_cursor = 0 WHERE id = $1`, routerID)
	if err := s.ApplyStage2(ctx, orgID, routerID); err != nil {
		t.Fatalf("re-apply: %v", err)
	}
	if st, _ := status(); st != ProvisionStatusReady {
		t.Fatalf("re-apply status = %q", st)
	}
	if d := rt.duplicateComments(); len(d) > 0 {
		t.Fatalf("re-apply duplicated rows: %v", d)
	}
	if rt.count() != firstCount {
		t.Fatalf("re-apply changed row count %d -> %d", firstCount, rt.count())
	}

	// 7. A RouterOS trap must end Failed with the step named.
	exec(`UPDATE routers SET provision_status = 'failed', stage2_cursor = 0 WHERE id = $1`, routerID)
	hub.failMenu = "/ip/hotspot/profile"
	if err := s.ApplyStage2(ctx, orgID, routerID); err == nil {
		t.Fatal("trap must fail the apply")
	}
	if st, detail := status(); st != ProvisionStatusFailed || !strings.HasPrefix(detail, "Configuration failed at ") || !strings.Contains(detail, "simulated RouterOS trap") {
		t.Fatalf("trap status = %q %q", st, detail)
	}
	hub.failMenu = ""

	// 8. A hub that answers fewer results than ops must end Failed.
	exec(`UPDATE routers SET stage2_cursor = 0 WHERE id = $1`, routerID)
	hub.truncateTo = 1
	if err := s.ApplyStage2(ctx, orgID, routerID); err == nil {
		t.Fatal("dropped ops must fail the apply")
	}
	if st, detail := status(); st != ProvisionStatusFailed || !strings.Contains(detail, "not delivered") {
		t.Fatalf("truncated status = %q %q", st, detail)
	}
	hub.truncateTo = 0

	// 9. Old Connect group without sensitive or policy: preflight stops the
	// apply. The named admin is not on the router, so the group cannot be
	// repaired and no RADIUS write is attempted.
	exec(`UPDATE routers SET stage2_cursor = 0 WHERE id = $1`, routerID)
	rt.groupPolicy = "read,write,api,test,reboot,!local,!telnet,!ssh,!ftp,!password,!web"
	if err := s.ApplyStage2(ctx, orgID, routerID); err == nil {
		t.Fatal("incomplete edge policy must fail preflight")
	}
	if _, detail := status(); !strings.Contains(detail, "preflight") || !strings.Contains(detail, "edge policy") {
		t.Fatalf("want preflight policy failure, got %q", detail)
	}
	t.Logf("simulation: %d exec batches, %d router rows after apply", len(hub.execs), firstCount)
}
