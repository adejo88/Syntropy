package fleet

import (
	"strings"
	"testing"
)

func TestRenderRSCContainsKeepaliveAndNas(t *testing.T) {
	rsc := RenderRSC(BootstrapParams{
		NasIdentifier:       "syn-abc123",
		PortalSlug:          "lab-gate",
		RadiusHost:          "radius.syntropy.io",
		RadiusSecret:        "secret",
		WGPrivateKey:        "PRIV",
		WGPublicKey:         "PUB",
		WGEndpoint:          "hub.syntropy.io:51820",
		WGAllowedIP:         "10.66.0.5/32",
		WGHubPublicKey:      "HUBPUB",
		HotspotLoginBase:    "http://10.10.0.1/login",
		PortalHost:          "gate.syntropy.io",
		PersistentKeepalive: 25,
	})
	for _, want := range []string{
		"persistent-keepalive=25s",
		"syn-abc123",
		"radius.syntropy.io",
		"nas-id",
		"gate.syntropy.io",
	} {
		if !strings.Contains(rsc, want) {
			t.Errorf("rsc missing %q\n%s", want, rsc)
		}
	}
}
