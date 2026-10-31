package fleet

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// seedParams is the production-shaped seed input: structural fields only —
// no WG keys, no RADIUS secret, no telemetry URL (those arrive at enroll).
func seedParams() BootstrapParams {
	return BootstrapParams{
		NasIdentifier:  "syn-abc123",
		PortalSlug:     "lab-gate",
		RouterID:       "550e8400-e29b-41d4-a716-446655440000",
		Mode:           BootstrapModeSeed,
		WGEndpoint:     "hub.syntropy.io:51820",
		PortalHost:     "gate.syntropy.io",
		APIHost:        "api.syntropy.io",
		InsecureFetch:  false,
		EdgeCACertURL:  "https://api.syntropy.io/pki/syntropy-root.crt",
		AntiSharing:    true,
		WANInterface:   "ether1",
		HotspotDNSName: "lab-gate.wifi",
		BridgePorts:    []string{"ether3", "ether4"},
		MgmtPort:       "ether2",
		WifiEnabled:    true,
		WifiSSID:       "Syntropy WIFI",
		WifiIface:      "wlan1",
	}
}

func seedIssue() EnrollIssue {
	return EnrollIssue{Token: "seedtokenseedtokenseedtoken12", ExpiresAt: time.Date(2026, 10, 6, 12, 0, 0, 0, time.UTC)}
}

func normalizeSeedGolden(rsc string) string {
	out := regexp.MustCompile(`generated-at=[^\n]*`).ReplaceAllString(rsc, "generated-at=NORMALIZED")
	return regexp.MustCompile(`\(expires [^)]*\)`).ReplaceAllString(out, "(expires NORMALIZED)")
}

func TestRenderSeedRSCGoldenFiles(t *testing.T) {
	combos := []struct {
		name string
		p    BootstrapParams
	}{
		{"seed-default", seedParams()},
		{"seed-nowifi", func() BootstrapParams { p := seedParams(); p.WifiEnabled = false; return p }()},
	}
	for _, c := range combos {
		c := c
		t.Run(c.name, func(t *testing.T) {
			got := normalizeSeedGolden(RenderSeedRSC(c.p, seedIssue(), "https://api.syntropy.io/v1/edge/enroll"))
			path := filepath.Join("testdata", "golden", c.name+".rsc")
			if *updateGolden {
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("golden missing — regenerate with: go test ./internal/fleet -run TestRenderSeedRSCGoldenFiles -update-golden: %v", err)
			}
			if got != string(want) {
				i := 0
				g, w := []rune(got), []rune(string(want))
				for i < len(g) && i < len(w) && g[i] == w[i] {
					i++
				}
				lo := i - 80
				if lo < 0 {
					lo = 0
				}
				hi := i + 80
				if hi > len(g) {
					hi = len(g)
				}
				t.Fatalf("seed golden %s drifted at offset %d\ncontext: %q", c.name, i, string(g[lo:hi]))
			}
		})
	}
}

func TestRenderSeedRSCContract(t *testing.T) {
	rsc := RenderSeedRSC(seedParams(), seedIssue(), "https://api.syntropy.io/v1/edge/enroll")

	// No server-side key material and no long-lived secrets in the artifact.
	for _, banned := range []string{
		"private-key=\"", "secret=\"", "password=\"", "radius_secret=", "admin_password=",
		"/v1/edge/telemetry/", "syntropy-telemetry",
	} {
		if strings.Contains(rsc, banned) {
			t.Errorf("seed artifact must not carry %q", banned)
		}
	}
	// Device-generated keypair + enroll exchange + parser.
	for _, want := range []string{
		"/interface wireguard add listen-port=13231 mtu=1420 name=wg-syntropy comment=syntropy-mgmt\n",
		"[/interface wireguard get [find name=wg-syntropy] public-key]",
		`url="https://api.syntropy.io/v1/edge/enroll" mode=https check-certificate=yes http-method=post`,
		`http-data=` + seedEnrollJSONExpr(),
		// P3 field fix: response goes to a file and is read back — the
		// version-sensitive output=user as-value path silently returned empty.
		`dst-path="syn-enroll.res"`,
		`[/file get syn-enroll.res contents]`,
		":global synField do={",
		`[$synField $synEnrollBody "radius_secret"]`,
		"enrollment rejected - check Admin",
		// globals drive the finalize
		"/ip address add address=$synTunnelIP interface=wg-syntropy comment=syntropy-mgmt",
		"allowed-address=$synTunnelSubnet endpoint-address=$synHubHost endpoint-port=$synHubPort",
		"/radius add service=hotspot,ppp address=$synRadiusHost secret=$synRadiusSecret authentication-port=$synRadiusAuthPort accounting-port=$synRadiusAcctPort timeout=3s src-address=$synTunnelIP comment=syntropy-radius",
		"/radius add service=login address=$synHubCoaIP secret=$synRadiusSecret timeout=1s comment=syntropy-coa-source",
		"mac-auth-password=$synMacAuth",
		// abort before half-configuring
		`:error "SYNTROPY: enrollment failed"`,
		// shared sections still present
		"syntropy-input-final-drop",
		"syntropy-block-doq",
		`/ip dhcp-server set [find name=hs-dhcp] lease-script="`,
		"/system scheduler add name=syntropy-rollback interval=90s",
		"rollback timer disarmed",
		// EN-04 footer truth
		"ether3, ether4 (hotspot bridge bridge-syntropy-hs)",
		"ether2 is OOB management",
	} {
		if !strings.Contains(rsc, want) {
			t.Errorf("seed render missing %q", want)
		}
	}
	// No telemetry section at all (pushed post-Online via MetricsEnableOps).
	if strings.Contains(rsc, "syntropy-telemetry") {
		t.Error("seed render must not install the telemetry scheduler (EN-15)")
	}
	// Ordering: CA import → WG keyless create → enroll → finalize.
	caIdx := strings.Index(rsc, "syntropy-root.crt")
	wgIdx := strings.Index(rsc, "device-generated keypair")
	enrollIdx := strings.Index(rsc, "/v1/edge/enroll")
	finIdx := strings.Index(rsc, "Finalizing the management tunnel")
	if !(caIdx < wgIdx && wgIdx < enrollIdx && enrollIdx < finIdx) {
		t.Fatalf("seed ordering wrong: ca=%d wg=%d enroll=%d finalize=%d", caIdx, wgIdx, enrollIdx, finIdx)
	}
}

// TestSeedEnrollJSONDecodes simulates RouterOS string decoding on the emitted
// enroll-body expression: unescape (\\ → \\, \\" → ") the quoted pieces,
// substitute the globals, and require the result to be valid JSON with the
// expected keys.
func TestSeedEnrollJSONDecodes(t *testing.T) {
	expr := seedEnrollJSONExpr()
	// Substitute the globals with quoted values (what RouterOS does at
	// runtime) and replace the version-pick expression - its quotes are
	// command syntax, not string literals, so the naive extractor below must
	// not see them.
	expr = strings.ReplaceAll(expr, "$"+seedVarToken, `"tok123"`)
	expr = strings.ReplaceAll(expr, "$"+seedVarUUID, `"syn-abc123"`)
	expr = strings.ReplaceAll(expr, "$"+seedVarPubKey, `"PUBKEYVALUE"`)
	expr = regexp.MustCompile(`\[:pick \[/system resource get version\] 0 \[:find \[/system resource get version\] " "\]\]`).ReplaceAllLiteralString(expr, `"7.20.2"`)
	// Pull every double-quoted literal out of the expression and decode it the
	// way RouterOS does at runtime.
	var literals []string
	for i := 0; i < len(expr); {
		if expr[i] == '"' {
			j := i + 1
			var lit []byte
			for j < len(expr) {
				if expr[j] == 92 && j+1 < len(expr) { // backslash
					lit = append(lit, expr[j+1])
					j += 2
					continue
				}
				if expr[j] == '"' {
					break
				}
				lit = append(lit, expr[j])
				j++
			}
			literals = append(literals, string(lit))
			i = j + 1
			continue
		}
		i++
	}
	body := strings.Join(literals, "")
	var parsed map[string]any
	if err := json.Unmarshal([]byte(body), &parsed); err != nil {
		t.Fatalf("decoded enroll body is not valid JSON: %v\nbody: %s", err, body)
	}
	for _, key := range []string{"token", "uuid", "pubkey", "board", "ros"} {
		if _, ok := parsed[key]; !ok {
			t.Errorf("enroll JSON missing key %q (body: %s)", key, body)
		}
	}
	if parsed["token"] != "tok123" || parsed["uuid"] != "syn-abc123" {
		t.Errorf("enroll JSON globals not substituted: %s", body)
	}
}

// P3 regression (2026-10-06 field failure): every seed-script global that the
// enroll flow reads MUST be declared with `:global NAME` on its own line —
// under /import a bare `:name [...]` is a syntax error (the router reported
// "syntax error (line 81 column 5)" because the pubkey read shipped as
// `:synPubKey [...]`).
func TestSeedGlobalsAreDeclared(t *testing.T) {
	rsc := RenderSeedRSC(seedParams(), seedIssue(), "https://syntropy.com.ng/v1/edge/enroll")
	for _, v := range []string{
		seedVarPubKey, seedVarToken, seedVarBody, seedFnField,
		seedVarTunnelIP, seedVarSubnet, seedVarHubHost, seedVarHubPort,
		seedVarHubKey, seedVarHubCoa, seedVarRadHost, seedVarRadAuth,
		seedVarRadAcct, seedVarRadSecret, seedVarEdgeUser, seedVarEdgePass,
		seedVarMacAuth, seedVarAdminUser, seedVarAdminPass,
		seedVarSyslog, seedVarHubErr,
	} {
		if !strings.Contains(rsc, ":global "+v+"\n") && !strings.Contains(rsc, ":global "+v+" ") &&
			!strings.Contains(rsc, ":global "+v+" do=") && !strings.Contains(rsc, `:global `+v+` "`) {
			t.Errorf("global %q is read but never declared with :global", v)
		}
	}
	// The specific field failure: no line may begin with `:syn` (a bare
	// undeclared name is parsed as a command and aborts the import).
	for _, line := range strings.Split(rsc, "\n") {
		if strings.HasPrefix(line, ":syn") {
			t.Errorf("bare undeclared global emitted: %q", line)
		}
	}
}
