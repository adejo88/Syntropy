package peers

import "testing"

func TestStoreUpsertGetDelete(t *testing.T) {
	s := NewStore("")
	p := s.Upsert(Peer{PublicKey: "pk1", AllowedIP: "10.66.0.2/32"})
	if p.PersistentKeepalive != 25 {
		t.Fatalf("keepalive default 25, got %d", p.PersistentKeepalive)
	}
	got, ok := s.Get("pk1")
	if !ok || got.AllowedIP != "10.66.0.2/32" {
		t.Fatal("get failed")
	}
	if len(s.List()) != 1 {
		t.Fatal("list size")
	}
	if !s.Delete("pk1") {
		t.Fatal("delete")
	}
	if _, ok := s.Get("pk1"); ok {
		t.Fatal("expected missing")
	}
}
