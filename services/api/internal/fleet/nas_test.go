package fleet

import (
	"context"
	"testing"
)

func TestEnsurePlatformNASNoSecretIsNoop(t *testing.T) {
	s := NewService(nil, nil, nil, "", "", "", "", "")
	if err := s.EnsurePlatformNAS(context.Background()); err != nil {
		t.Fatalf("empty secret must not fail API boot: %v", err)
	}
}

func TestPlatformNASCatchAllConstants(t *testing.T) {
	if platformNASName != "0.0.0.0/0" {
		t.Fatalf("nasname=%q want 0.0.0.0/0 (FreeRADIUS matches source IP, not NAS-Identifier)", platformNASName)
	}
	if platformNASShort != "syntropy-cgnat" {
		t.Fatalf("shortname=%q want syntropy-cgnat", platformNASShort)
	}
}
