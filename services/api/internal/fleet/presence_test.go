package fleet

import (
	"encoding/json"
	"testing"
)

func TestPushTransitionFiresOncePerChange(t *testing.T) {
	online := "online"
	transition, send := PushTransition(&online, "offline")
	if !send || transition != "down" {
		t.Fatalf("down: %s %v", transition, send)
	}
	offline := "offline"
	if _, send := PushTransition(&offline, "offline"); send {
		t.Fatal("second offline must not send")
	}
	back, send := PushTransition(&offline, "online")
	if !send || back != "back" {
		t.Fatalf("back: %s %v", back, send)
	}
	if _, send := PushTransition(nil, "offline"); send {
		t.Fatal("first observation must not send")
	}
}

func TestPushBodyHasNamesOnly(t *testing.T) {
	body := PushBody("Shop", "Edge", "down")
	raw, _ := json.Marshal(map[string]string{
		"site_name":   "Shop",
		"router_name": "Edge",
		"transition":  "down",
		"body":        body,
	})
	text := string(raw)
	if body != "Shop: Edge is offline." {
		t.Fatal(body)
	}
	for _, forbidden := range []string{"phone", "wg_public_key", "0803"} {
		if contains(text, forbidden) {
			t.Fatalf("payload contains %s", forbidden)
		}
	}
}

func contains(s, part string) bool {
	return len(s) >= len(part) && (s == part || len(part) == 0 || (len(s) > 0 && (stringIndex(s, part) >= 0)))
}

func stringIndex(s, part string) int {
	for i := 0; i+len(part) <= len(s); i++ {
		if s[i:i+len(part)] == part {
			return i
		}
	}
	return -1
}
