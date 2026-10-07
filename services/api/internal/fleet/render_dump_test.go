package fleet

import (
	"os"
	"testing"
)

// TestDumpRenderForBench writes a full render to /tmp for manual inspection.
// Guarded by an env var so CI never runs it as a test body — it asserts nothing.
func TestDumpRenderForBench(t *testing.T) {
	if os.Getenv("SYNTROPY_DUMP_RENDER") == "" {
		t.Skip("set SYNTROPY_DUMP_RENDER=1 to write /tmp/syntropy-render.rsc")
	}
	p := fullModeParams()
	p.AdminUser = "synops-abcd1234"
	p.AdminPass = "secret-value-123"
	p.MgmtPort = "ether2"
	p.BridgePorts = []string{"ether3", "ether4"}
	p.WifiEnabled = true
	p.EdgeCACertURL = "https://api.syntropy.io/pki/syntropy-root.crt"
	p.TelemetryURL = "https://gate.syntropy.io/v1/edge/telemetry/tokentest"
	if err := os.WriteFile("/tmp/syntropy-render.rsc", []byte(RenderRSC(p)), 0o600); err != nil {
		t.Fatal(err)
	}
}
