package fleet

import "testing"

func TestSoleRouterSlug(t *testing.T) {
	if got, ok := SoleRouterSlug("main", false, 1, "main-router"); !ok || got != "main-router" {
		t.Fatalf("legacy default should use the only hotspot, got %q %v", got, ok)
	}
	if _, ok := SoleRouterSlug("main", true, 1, "main-router"); ok {
		t.Fatal("a router named main is not rewritten")
	}
	if _, ok := SoleRouterSlug("other", false, 1, "main-router"); ok {
		t.Fatal("only the captive default is rewritten")
	}
	if _, ok := SoleRouterSlug("main", false, 2, "main-router"); ok {
		t.Fatal("two hotspots must not be guessed")
	}
	if _, ok := SoleRouterSlug("main", false, 0, ""); ok {
		t.Fatal("no hotspot")
	}
}
