package coa

import "testing"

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
