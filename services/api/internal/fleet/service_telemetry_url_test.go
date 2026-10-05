package fleet

import "testing"

// RB-01 lab fix: the beacon must carry the API's explicit port when the
// derived host is a raw IP, or the router's fetch dies on port 80.
func TestTelemetryBaseURLLabAndProd(t *testing.T) {
	lab := &Service{portalHost: "http://localhost:3000", apiBase: "http://localhost:8088", wgEndpoint: "192.168.1.177:51820"}
	if got := lab.telemetryBaseURL("tok"); got != "http://192.168.1.177:8088/v1/edge/telemetry/tok" {
		t.Fatalf("lab: got %q", got)
	}
	prod := &Service{portalHost: "https://gate.syntropy.io", apiBase: "https://api.syntropy.io", wgEndpoint: "hub.syntropy.io:51820"}
	if got := prod.telemetryBaseURL("tok"); got != "https://gate.syntropy.io/v1/edge/telemetry/tok" {
		t.Fatalf("prod: got %q", got)
	}
	rawIPBase := &Service{portalHost: "http://102.92.22.55:8080", apiBase: "http://102.92.22.55:8080", wgEndpoint: "102.92.22.55:51820"}
	if got := rawIPBase.telemetryBaseURL("tok"); got != "http://102.92.22.55:8080/v1/edge/telemetry/tok" {
		t.Fatalf("raw-ip-base: got %q", got)
	}
}
