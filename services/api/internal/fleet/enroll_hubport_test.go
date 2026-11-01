package fleet

import "testing"

func TestHubEndpointPortFromEnv(t *testing.T) {
	cases := map[string]int{
		"192.168.1.177:51821":   51821,
		"syntropy.com.ng:51820": 51820,
		"192.168.1.177":         51820,
		"":                      51820,
		"host:0":                51820,
		"host:99999":            51820,
		"host:abc":              51820,
		"[fd00::1]:51821":       51820,
	}
	for in, want := range cases {
		if got := hubEndpointPort(in); got != want {
			t.Errorf("hubEndpointPort(%q) = %d, want %d", in, got, want)
		}
	}
}
