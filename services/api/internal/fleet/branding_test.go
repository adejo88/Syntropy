package fleet

import (
	"encoding/json"
	"testing"
)

func TestSanitizeBrandingJSONRejectsJavascript(t *testing.T) {
	raw, _ := json.Marshal(map[string]any{"logo_url": "javascript:alert(1)", "welcome_message": "hi"})
	if _, err := sanitizeBrandingJSON(raw); err == nil {
		t.Fatal("expected reject")
	}
}

func TestSanitizeBrandingJSONKeepsHTTPS(t *testing.T) {
	raw, _ := json.Marshal(map[string]any{"logo_url": "https://cdn.example.com/a.png"})
	out, err := sanitizeBrandingJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	_ = json.Unmarshal(out, &m)
	if m["logo_url"] != "https://cdn.example.com/a.png" {
		t.Fatalf("%v", m)
	}
}

func TestSanitizeBrandingJSONKeepsPublicMediaPath(t *testing.T) {
	path := "/v1/public/sites/550e8400-e29b-41d4-a716-446655440000/media/logo"
	raw, _ := json.Marshal(map[string]any{"logo_url": path, "show_logo": false, "enable_online_payment": false})
	out, err := sanitizeBrandingJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	_ = json.Unmarshal(out, &m)
	if m["logo_url"] != path {
		t.Fatalf("logo_url=%v", m["logo_url"])
	}
	if m["show_logo"] != false {
		t.Fatalf("show_logo=%v", m["show_logo"])
	}
}
