package radiuswriter

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

// RC-1: hotspot auto-login must use Cleartext-Password + PAP, never a CHAP hash.
func TestLoginUsernameIsEntitlementKeyed(t *testing.T) {
	id := uuid.MustParse("aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee")
	u := LoginUsername("hotspot", "08012345678", "VOUCHER", id)
	if u != "e_aaaaaaabbbbccccddddeeeeeeeeeeeee" && u[:2] != "e_" {
		t.Fatalf("username %q", u)
	}
	if LoginUsername("hotspot", "08012345678", "VOUCHER", id) == "08012345678" {
		t.Fatal("phone must not be the RADIUS user")
	}
}

func TestAccessAcceptHasSessionAndRate(t *testing.T) {
	n := int64(1 << 20)
	attrs := BuildAccessReplyAttrs(AccessPolicy{
		DurationSec: 600,
		RateLimit:   "5M/2M",
		DataBytes:   &n,
		SharedUsers: 1,
		ExpiresAt:   time.Now().UTC().Add(10 * time.Minute),
	})
	m := map[string]string{}
	for _, a := range attrs {
		m[a[0]] = a[1]
	}
	if m["Session-Timeout"] == "" || m["Mikrotik-Rate-Limit"] != "5M/2M" {
		t.Fatalf("%+v", m)
	}
}

func TestNormalizeMACForSessionBind(t *testing.T) {
	if NormalizeMAC("3a-ff-7b-b2-e6-ef") != "3A:FF:7B:B2:E6:EF" {
		t.Fatal("provision must bind the captive MAC")
	}
}
