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
