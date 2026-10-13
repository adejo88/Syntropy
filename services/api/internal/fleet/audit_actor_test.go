package fleet

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// Enrollment writes audit_logs rows with a device actor (the router itself,
// via auditlog.ActorDevice + ActorDeviceID) inside the same transaction as
// the token consume. If the check constraint does not allow that value,
// Postgres aborts the enroll and the router only sees error=ENROLL_REJECTED.
func TestEnrollAuditActorIsAllowed(t *testing.T) {
	src, err := os.ReadFile("enroll.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"auditlog.ActorDevice", "ActorDeviceID", "\"router.enroll\"", "\"router.enroll.rejected\"",
	} {
		if !strings.Contains(string(src), want) {
			t.Fatalf("enroll.go no longer records %s via auditlog; update this test with it", want)
		}
	}
	allowed := auditActorTypes(t)
	if !allowed["device"] {
		t.Fatalf("audit_logs actor_type check is %v, missing device — enroll will roll back", keys(allowed))
	}
}

func auditActorTypes(t *testing.T) map[string]bool {
	t.Helper()
	dir := filepath.Join("..", "..", "migrations")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var ups []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".up.sql") {
			ups = append(ups, e.Name())
		}
	}
	sort.Strings(ups)
	inRe := regexp.MustCompile(`actor_type IN \(([^)]+)\)`)
	allowed := map[string]bool{}
	for _, name := range ups {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		text := string(b)
		if !strings.Contains(text, "audit_logs") && !strings.Contains(text, "actor_type IN") {
			continue
		}
		m := inRe.FindStringSubmatch(text)
		if m == nil {
			continue
		}
		if !strings.Contains(text, "audit_logs") && !strings.Contains(text, "actor_type") {
			continue
		}
		allowed = map[string]bool{}
		for _, part := range strings.Split(m[1], ",") {
			part = strings.Trim(strings.TrimSpace(part), "'")
			if part != "" {
				allowed[part] = true
			}
		}
	}
	if len(allowed) == 0 {
		t.Fatal("no audit_logs actor_type check found in migrations")
	}
	return allowed
}

func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
