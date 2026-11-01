package migrations

import (
	"os"
	"strings"
	"testing"
)

// Router deletes must not need to mutate append-only audit rows.
func TestAuditActorDeviceFKDropped(t *testing.T) {
	b, err := os.ReadFile("000056_audit_actor_device_no_fk.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "DROP CONSTRAINT IF EXISTS audit_logs_actor_device_id_fkey") {
		t.Fatal("000056 must drop audit_logs_actor_device_id_fkey")
	}
}
