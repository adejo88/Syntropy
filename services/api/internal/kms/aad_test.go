package kms

import (
	"testing"

	"github.com/google/uuid"
)

func TestAADFormat(t *testing.T) {
	id := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	got := string(AAD(id, PurposePaystack))
	want := "11111111-1111-1111-1111-111111111111||paystack"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}
