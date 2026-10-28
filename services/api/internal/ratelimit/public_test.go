package ratelimit

import (
	"testing"

	"github.com/google/uuid"
)

func bucketLen(l *Limiter, key string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.buckets[key])
}

// Org A filling its own bucket must not move org B's counter. Each public
// write route has its own limiter; the key is the server-resolved org id.
func TestOrgCapDoesNotIncrementOtherOrg(t *testing.T) {
	cases := []struct {
		name  string
		lim   *Limiter
		cap   int
		allow func(uuid.UUID) bool
	}{
		{"portal/intents", IntentOrg, 60, AllowIntentOrg},
		{"portal/redeem", RedeemOrg, 600, AllowRedeemOrg},
		{"edge/enroll", EnrollOrg, 30, AllowEnrollOrg},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			orgA, orgB := uuid.New(), uuid.New()
			keyA, keyB := "org:"+orgA.String(), "org:"+orgB.String()
			if bucketLen(tc.lim, keyA) != 0 || bucketLen(tc.lim, keyB) != 0 {
				t.Fatal("org buckets were not empty")
			}
			for i := 0; i < tc.cap; i++ {
				if !tc.allow(orgA) {
					t.Fatalf("org A denied at %d, cap %d", i+1, tc.cap)
				}
			}
			if n := bucketLen(tc.lim, keyB); n != 0 {
				t.Fatalf("org A hitting the cap incremented org B to %d", n)
			}
			if tc.allow(orgA) {
				t.Fatal("org A allowed past its cap")
			}
			if n := bucketLen(tc.lim, keyA); n != tc.cap {
				t.Fatalf("org A counter = %d, want %d (the denying call must not append)", n, tc.cap)
			}
			if n := bucketLen(tc.lim, keyB); n != 0 {
				t.Fatalf("org A denial incremented org B to %d", n)
			}
			if !tc.allow(orgB) {
				t.Fatal("org B was capped by org A's traffic")
			}
			if n := bucketLen(tc.lim, keyB); n != 1 {
				t.Fatalf("org B counter = %d, want 1", n)
			}
		})
	}
}
