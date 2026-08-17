package fleet

import "testing"

func TestFormatPeerIP(t *testing.T) {
	if got := FormatPeerIP("10.0.0", 2); got != "10.0.0.2/32" {
		t.Fatalf("got %s", got)
	}
}

func TestValidPeerOctet(t *testing.T) {
	if ValidPeerOctet(1) || ValidPeerOctet(0) || ValidPeerOctet(255) || ValidPeerOctet(256) {
		t.Fatal("network/broadcast/hub octets are reserved")
	}
	if !ValidPeerOctet(2) || !ValidPeerOctet(254) {
		t.Fatal("usable host octets")
	}
}

func TestNextPeerOctetWraps(t *testing.T) {
	n, ok := NextPeerOctet(254)
	if !ok || n != 2 {
		t.Fatalf("wrap: %d %v", n, ok)
	}
	n, ok = NextPeerOctet(10)
	if !ok || n != 11 {
		t.Fatalf("inc: %d %v", n, ok)
	}
}

func TestShouldUsePlatformRADIUS(t *testing.T) {
	if ShouldUsePlatformRADIUS("") || ShouldUsePlatformRADIUS("short") {
		t.Fatal("empty/short secret")
	}
	if !ShouldUsePlatformRADIUS("sixteen-bytes-ok") {
		t.Fatal("16+ ok")
	}
}
