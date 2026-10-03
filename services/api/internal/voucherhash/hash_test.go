package voucherhash

import (
	"bytes"
	"crypto/sha256"
	"testing"

	"github.com/google/uuid"
)

var (
	orgA = uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa")
	orgB = uuid.MustParse("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb")
)

func newTestHasher(t *testing.T) *Hasher {
	t.Helper()
	h, err := New(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestNewRejectsShortKey(t *testing.T) {
	if _, err := New([]byte("short")); err == nil {
		t.Fatal("a 5-byte master must not produce a hasher")
	}
}

func TestCodeHashIsDeterministicAndOrgScoped(t *testing.T) {
	h := newTestHasher(t)
	a1, err := h.CodeHash(orgA, "ABC123XY")
	if err != nil {
		t.Fatal(err)
	}
	a2, _ := h.CodeHash(orgA, "ABC123XY")
	if !bytes.Equal(a1, a2) {
		t.Fatal("lookup depends on the hash being reproducible")
	}
	b1, _ := h.CodeHash(orgB, "ABC123XY")
	if bytes.Equal(a1, b1) {
		t.Fatal("two orgs must not share a digest for the same code")
	}
	if len(a1) != 32 {
		t.Fatalf("len %d", len(a1))
	}
}

// The point of D4: a stolen table must not be crackable with the code alphabet
// alone. A bare sha256 is, so the digest must differ from it.
func TestCodeHashIsNotBareSHA256(t *testing.T) {
	h := newTestHasher(t)
	got, err := h.CodeHash(orgA, "ABC123XY")
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("ABC123XY"))
	if bytes.Equal(got, sum[:]) {
		t.Fatal("keyed hash collapsed to the legacy digest")
	}
}

// A different master key must give a different digest for the same org+code,
// otherwise rotating the KMS key would not invalidate a leaked pepper.
func TestPepperDependsOnMaster(t *testing.T) {
	h1, _ := New(make([]byte, 32))
	k2 := make([]byte, 32)
	k2[0] = 1
	h2, _ := New(k2)
	a, _ := h1.CodeHash(orgA, "ABC123XY")
	b, _ := h2.CodeHash(orgA, "ABC123XY")
	if bytes.Equal(a, b) {
		t.Fatal("master key does not affect the digest")
	}
}

func TestPepperStableAndDistinct(t *testing.T) {
	h := newTestHasher(t)
	p1, err := h.Pepper(orgA)
	if err != nil {
		t.Fatal(err)
	}
	p2, _ := h.Pepper(orgA)
	pb, _ := h.Pepper(orgB)
	if !bytes.Equal(p1, p2) || bytes.Equal(p1, pb) {
		t.Fatal("pepper must be stable per org and distinct across orgs")
	}
}
