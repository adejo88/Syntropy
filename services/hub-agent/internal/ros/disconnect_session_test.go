package ros

import (
	"strings"
	"testing"
)

func TestDisconnectSessionTargetsExactAccountingSession(t *testing.T) {
	op := Op{
		Menu: "/ip/hotspot/active", Action: OpDisconnectSession,
		Params: map[string]string{"user": "ada", "session_id": "80000015"},
	}
	if err := ValidateOps([]Op{op}); err != nil {
		t.Fatal(err)
	}
	var got [][]string
	sentinel := newFakeROS(t, func(words []string) [][]string {
		got = append(got, words)
		switch words[0] {
		case "/login":
			return [][]string{{"!done"}}
		case "/ip/hotspot/active/print":
			return [][]string{{"!re", "=.id=*A", "=user=ada", "=session-id=80000015"}, {"!done"}}
		default:
			return [][]string{{"!done"}}
		}
	})
	api := &apiConn{conn: sentinel}
	if err := api.login("u", "p"); err != nil {
		t.Fatal(err)
	}
	ok, errMsg, _ := execOp(api, op)
	if !ok || errMsg != "" {
		t.Fatalf("targeted disconnect: ok=%v err=%q", ok, errMsg)
	}
	printQuery := strings.Join(got[1], " ")
	if !strings.Contains(printQuery, "?user=ada") || !strings.Contains(printQuery, "?session-id=80000015") {
		t.Fatalf("query was not session-scoped: %v", got[1])
	}
	if len(got) != 3 || got[2][0] != "/ip/hotspot/active/remove" || len(got[2]) != 2 || got[2][1] != "=.id=*A" {
		t.Fatalf("unexpected removal: %v", got)
	}
}

func TestDisconnectSessionRejectsInvalidSelectors(t *testing.T) {
	for _, params := range []map[string]string{
		{"user": "ada", "session_id": ""},
		{"user": "ada", "unknown": "80000015"},
		{"session_id": "80000015"},
	} {
		if err := ValidateOps([]Op{{Menu: "/ip/hotspot/active", Action: OpDisconnectSession, Params: params}}); err == nil {
			t.Fatalf("invalid selectors accepted: %v", params)
		}
	}
}
