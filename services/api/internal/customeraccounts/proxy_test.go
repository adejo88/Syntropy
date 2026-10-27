package customeraccounts

import (
	"net/http/httptest"
	"testing"
)

func TestCustomerProxyTrust(t *testing.T) {
	h, err := NewHandler(nil, "https://portal.test").WithTrustedProxies("127.0.0.1/32,10.0.0.0/8")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct{ peer, header, want string }{{"198.51.100.2:123", "1.2.3.4", "198.51.100.2"}, {"127.0.0.1:123", "forged, 198.51.100.2, 10.0.0.2", "198.51.100.2"}, {"127.0.0.1:123", "malformed", "127.0.0.1"}}
	for _, c := range cases {
		r := httptest.NewRequest("POST", "/", nil)
		r.RemoteAddr = c.peer
		r.Header.Set("X-Forwarded-For", c.header)
		if got := h.clientIP(r); got != c.want {
			t.Errorf("got %q want %q", got, c.want)
		}
	}
	if _, err = NewHandler(nil, "").WithTrustedProxies("not a CIDR"); err == nil {
		t.Fatal("invalid proxy setting accepted")
	}
}
