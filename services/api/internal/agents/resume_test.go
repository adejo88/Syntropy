package agents

import (
	"testing"
	"time"
)

func TestSessionStillValid(t *testing.T) {
	now := time.Date(2026, 8, 22, 12, 0, 0, 0, time.UTC)
	lim := int64(1_000)
	cases := []struct {
		name string
		s    ResumeSnapshot
		want bool
	}{
		{
			name: "active future under cap",
			s:    ResumeSnapshot{Status: "active", Source: "voucher", ExpiresAt: now.Add(time.Hour), BytesUsed: 10, BytesLimit: &lim},
			want: true,
		},
		{
			name: "grace still counts",
			s:    ResumeSnapshot{Status: "grace", Source: "voucher", ExpiresAt: now.Add(time.Minute)},
			want: true,
		},
		{
			name: "expired wall clock",
			s:    ResumeSnapshot{Status: "active", Source: "voucher", ExpiresAt: now.Add(-time.Second)},
			want: false,
		},
		{
			name: "revoked",
			s:    ResumeSnapshot{Status: "revoked", Source: "voucher", ExpiresAt: now.Add(time.Hour)},
			want: false,
		},
		{
			name: "data cap hit",
			s:    ResumeSnapshot{Status: "active", Source: "voucher", ExpiresAt: now.Add(time.Hour), BytesUsed: 1000, BytesLimit: &lim},
			want: false,
		},
		{
			name: "payment source not voucher resume",
			s:    ResumeSnapshot{Status: "active", Source: "payment", ExpiresAt: now.Add(time.Hour)},
			want: false,
		},
		{
			name: "unlimited data",
			s:    ResumeSnapshot{Status: "active", Source: "voucher", ExpiresAt: now.Add(time.Hour), BytesUsed: 9e12},
			want: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := SessionStillValid(tc.s, now); got != tc.want {
				t.Fatalf("got %v want %v", got, tc.want)
			}
		})
	}
}

func TestErrSessionExpiredDistinct(t *testing.T) {
	if ErrSessionExpired == ErrVoucherUsed {
		t.Fatal("must be distinct")
	}
	if ErrSessionExpired.Error() != "session expired" {
		t.Fatalf("%q", ErrSessionExpired.Error())
	}
}
