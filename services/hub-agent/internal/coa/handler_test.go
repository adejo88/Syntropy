package coa

import "testing"

func TestEncodeAttr(t *testing.T) {
	b := encodeAttr(1, []byte("e_abc"))
	if len(b) != 2+5 || b[0] != 1 || int(b[1]) != 7 {
		t.Fatalf("%v", b)
	}
}
