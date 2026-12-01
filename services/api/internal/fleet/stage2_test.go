package fleet

import (
	"strings"
	"testing"
)

func TestConfirmStage1ResultBody(t *testing.T) {
	if got := (ConfirmStage1Result{Status: "ok"}).Body(); got != "status=ok\n" {
		t.Fatalf("ok body %q", got)
	}
	if got := (ConfirmStage1Result{Status: "wait", Reason: "no handshake yet"}).Body(); !strings.Contains(got, "status=wait") {
		t.Fatalf("wait body %q", got)
	}
}

func TestProvisionStatusConstants(t *testing.T) {
	for _, s := range []string{
		ProvisionStatusPendingPaste, ProvisionStatusConnected,
		ProvisionStatusConfiguring, ProvisionStatusReady, ProvisionStatusFailed,
	} {
		if s == "" {
			t.Fatal("empty status constant")
		}
	}
}
