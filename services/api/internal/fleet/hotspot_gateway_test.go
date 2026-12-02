package fleet

import "testing"

func TestHotspotGatewayIP(t *testing.T) {
	base := func(s string) *string { return &s }
	cases := []struct {
		name    string
		applied string
		desired string
		login   *string
		want    string
	}{
		{"configuration hotspot service", `{"services":[{"mode":"pppoe","enabled":true,"gateway_cidr":"10.30.0.1/24"},{"mode":"hotspot","enabled":true,"gateway_cidr":"10.20.3.1/24"}]}`, "", nil, "10.20.3.1"},
		{"configuration default subnet", `{"services":[{"mode":"hotspot","enabled":true}]}`, "", nil, "10.20.0.1"},
		{"configuration legacy shim", `{"hs_gateway_cidr":"10.20.7.1/24"}`, "", nil, "10.20.7.1"},
		{"disabled hotspot is skipped", `{"services":[{"mode":"hotspot","enabled":false,"gateway_cidr":"10.20.9.1/24"}]}`, `{"services":{"hotspot":true},"hotspot":{"gateway_cidr":"10.40.0.1/24"}}`, nil, "10.40.0.1"},
		{"phase B custom /16", "", `{"services":{"hotspot":true},"hotspot":{"custom_subnet":true}}`, nil, "10.54.0.1"},
		{"phase B explicit", "", `{"services":{"hotspot":true},"hotspot":{"gateway_cidr":"10.54.0.1/16"}}`, nil, "10.54.0.1"},
		{"phase B default", "", `{"services":{"hotspot":true},"hotspot":{}}`, nil, "10.10.0.1"},
		{"login base IP host", "", "", base("http://172.16.5.1/login"), "172.16.5.1"},
		{"login base DNS host is not a gateway", "", "", base("http://login.hotspot/login"), ""},
		{"public address is never a gateway", `{"services":[{"mode":"hotspot","enabled":true,"gateway_cidr":"8.8.8.1/24"}]}`, "", nil, ""},
		{"nothing known", "", "", nil, ""},
		{"garbage json", "{", "{", nil, ""},
	}
	for _, c := range cases {
		if got := HotspotGatewayIP([]byte(c.applied), []byte(c.desired), c.login); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
