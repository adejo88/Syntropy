package fleet

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHubPublicKey(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/internal/v1/wg/status" {
			t.Errorf("path %s", r.URL.Path)
		}
		if r.Header.Get("X-Hub-Token") != "tok" {
			t.Errorf("token %q", r.Header.Get("X-Hub-Token"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"public_key":"abc123","interface_up":true}`))
	}))
	defer srv.Close()

	key, err := NewHubClient(srv.URL, "tok").HubPublicKey(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if key != "abc123" {
		t.Fatalf("key %q", key)
	}
}
