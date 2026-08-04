package socket

import (
	"context"
	"errors"
	"testing"
)

func TestProvisionRequiresTarget(t *testing.T) {
	a := NewAdapter()
	ctx := context.Background()
	err := a.ProvisionUser(ctx, "", "u", "p", "1M/1M", 60)
	if err == nil {
		t.Fatal("expected error for empty target")
	}
	if !errors.Is(err, ErrWGDown) {
		t.Fatalf("want WG_DOWN, got %v", err)
	}
	if Code(err) != "WG_DOWN" {
		t.Fatalf("Code = %s", Code(err))
	}
	if err := a.ProvisionUser(ctx, "10.66.0.2", "u", "p", "1M/1M", 60); err != nil {
		t.Fatal(err)
	}
}

func TestKickAndDisableLab(t *testing.T) {
	a := NewAdapter()
	ctx := context.Background()
	if err := a.DisableUser(ctx, "10.66.0.2", "u"); err != nil {
		t.Fatal(err)
	}
	if err := a.KickUser(ctx, "10.66.0.2", "u"); err != nil {
		t.Fatal(err)
	}
}
