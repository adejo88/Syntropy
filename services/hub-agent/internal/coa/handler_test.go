package coa

import (
	"crypto/hmac"
	"crypto/md5"
	"testing"
)

func TestEncodeAttr(t *testing.T) {
	b := encodeAttr(1, []byte("e_abc"))
	if len(b) != 2+5 || b[0] != 1 || int(b[1]) != 7 {
		t.Fatalf("%v", b)
	}
}

func TestDisconnectPacketHasMessageAuthenticator(t *testing.T) {
	pkt := buildPacket(40, "secret", "e_user", "sess-1", "syn-nas", nil)
	if pkt[0] != 40 {
		t.Fatalf("code %d", pkt[0])
	}
	if pkt[20] != 80 {
		t.Fatal("Message-Authenticator must be the first attribute")
	}
	if !hasAttr(pkt, 80) {
		t.Fatal("missing Message-Authenticator")
	}
	if !hasAttr(pkt, 1) || !hasAttr(pkt, 44) {
		t.Fatal("User-Name and Acct-Session-Id required")
	}
	ma := attrValue(pkt, 80)
	if len(ma) != 16 {
		t.Fatalf("Message-Authenticator length %d", len(ma))
	}
	zero := true
	for _, b := range ma {
		if b != 0 {
			zero = false
			break
		}
	}
	if zero {
		t.Fatal("Message-Authenticator must not be all zeros")
	}
}

func TestDisconnectAuthenticatorCoversMessageAuthenticator(t *testing.T) {
	const secret = "secret"
	pkt := buildPacket(40, secret, "e_user", "sess-1", "syn-nas", nil)
	auth := append([]byte(nil), pkt[4:20]...)
	ma := append([]byte(nil), attrValue(pkt, 80)...)
	zeroed := append([]byte(nil), pkt...)
	off := attrOffset(zeroed, 80)
	if off < 22 {
		t.Fatal("could not locate Message-Authenticator")
	}
	copy(zeroed[off:off+16], make([]byte, 16))
	mac := hmac.New(md5.New, []byte(secret))
	mac.Write(zeroed)
	if !hmac.Equal(mac.Sum(nil), ma) {
		t.Fatal("Message-Authenticator was not taken over the request authenticator")
	}
	copy(zeroed[4:20], make([]byte, 16))
	sum := md5.New()
	sum.Write(zeroed)
	sum.Write([]byte(secret))
	if !hmac.Equal(sum.Sum(nil), auth) {
		t.Fatal("request authenticator was not the accounting-style digest")
	}
}

func TestClassicPacketOmitsMessageAuthenticator(t *testing.T) {
	const secret = "secret"
	pkt := buildPacketClassic(40, secret, "e_user", "sess-1", "syn-nas", nil)
	if hasAttr(pkt, 80) {
		t.Fatal("classic packet must not carry Message-Authenticator")
	}
	if hasAttr(pkt, 55) {
		t.Fatal("event timestamp is not part of the classic packet")
	}
	auth := append([]byte(nil), pkt[4:20]...)
	zeroed := append([]byte(nil), pkt...)
	copy(zeroed[4:20], make([]byte, 16))
	sum := md5.New()
	sum.Write(zeroed)
	sum.Write([]byte(secret))
	if !hmac.Equal(sum.Sum(nil), auth) {
		t.Fatal("classic authenticator was not the accounting-style digest")
	}
}

func TestMikrotikRateLimitCoA(t *testing.T) {
	pkt := buildPacket(43, "secret", "e_user", "sess-1", "syn-nas", map[string]string{
		"Mikrotik-Rate-Limit": "512k/512k",
		"Session-Timeout":     "60",
	})
	vsa := attrValue(pkt, 26)
	if len(vsa) < 6 {
		t.Fatalf("vsa %v", vsa)
	}
	vendor := uint32(vsa[0])<<24 | uint32(vsa[1])<<16 | uint32(vsa[2])<<8 | uint32(vsa[3])
	if vendor != 14988 || vsa[4] != 8 {
		t.Fatalf("vendor attr %d type %d", vendor, vsa[4])
	}
	if string(vsa[6:]) != "512k/512k" {
		t.Fatalf("rate %q", vsa[6:])
	}
	if !hasAttr(pkt, 27) {
		t.Fatal("session timeout still required")
	}
}

func TestMapRadiusCode(t *testing.T) {
	if c, ok := mapCode(41); !ok || c != "Disconnect-ACK" {
		t.Fatal(c)
	}
	if c, ok := mapCode(42); !ok || c != "Disconnect-NAK" {
		t.Fatal(c)
	}
	if c, ok := mapCode(44); !ok || c != "CoA-ACK" {
		t.Fatal(c)
	}
	if c, ok := mapCode(45); !ok || c != "CoA-NAK" {
		t.Fatal(c)
	}
}
