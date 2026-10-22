package ratelimit

import (
	"fmt"
	"testing"
	"time"
)

func TestLimiterAllowsUpToLimit(t *testing.T) {
	l := New(2, time.Minute)
	if !l.Allow("a") || !l.Allow("a") || l.Allow("a") {
		t.Fatal("limit not enforced")
	}
}

func TestLimiterEvictsExpiredKeys(t *testing.T) {
	now := time.Unix(1000, 0)
	l := New(5, time.Minute)
	l.maxKeys = 10
	l.now = func() time.Time { return now }
	for i := 0; i < 10; i++ {
		l.Allow(fmt.Sprint("old", i))
	}
	now = now.Add(2 * time.Minute)
	l.Allow("new")
	if len(l.buckets) != 1 {
		t.Fatalf("expected only new key, got %d", len(l.buckets))
	}
}

func TestLimiterCapsKeys(t *testing.T) {
	l := New(5, time.Hour)
	l.maxKeys = 100
	for i := 0; i < 10000; i++ {
		l.Allow(fmt.Sprint("k", i))
	}
	if len(l.buckets) > 100 {
		t.Fatalf("map grew to %d keys", len(l.buckets))
	}
}
