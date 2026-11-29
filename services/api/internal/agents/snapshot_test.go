package agents

import (
	"encoding/json"
	"testing"
)

func TestSnapshotIntReadsSharedUsers(t *testing.T) {
	snap := json.RawMessage(`{"name":"Family","shared_users":4,"duration_sec":604800}`)
	if got := snapshotInt(snap, "shared_users"); got != 4 {
		t.Fatalf("shared_users=%d", got)
	}
	if got := snapshotInt(snap, "duration_sec"); got != 604800 {
		t.Fatalf("duration_sec=%d", got)
	}
	if got := snapshotInt(snap, "missing"); got != 0 {
		t.Fatalf("missing=%d", got)
	}
	if got := snapshotInt(json.RawMessage(`not-json`), "shared_users"); got != 0 {
		t.Fatalf("invalid=%d", got)
	}
}
