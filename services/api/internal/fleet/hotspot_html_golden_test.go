package fleet

import (
	"os"
	"path/filepath"
	"testing"
)

// The router-served pages are the other half of the portal handoff. The web
// simulation (apps/web/src/lib/hotspot-handoff.sim.test.ts) executes these
// exact bytes, so any change to them must be a reviewed golden update:
//
//	go test ./internal/fleet -run TestHotspotHTMLGolden -update-golden
func TestHotspotHTMLGolden(t *testing.T) {
	for _, file := range HotspotHTMLFiles {
		got := HotspotHTML("https://gate.example", "shop", file)
		path := filepath.Join("testdata", "golden", "hotspot", file)
		if *updateGolden {
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("golden missing — regenerate with: go test ./internal/fleet -run TestHotspotHTMLGolden -update-golden: %v", err)
		}
		if string(want) != got {
			t.Errorf("%s drifted from testdata/golden/hotspot/%s; review, then run with -update-golden", file, file)
		}
	}
}
