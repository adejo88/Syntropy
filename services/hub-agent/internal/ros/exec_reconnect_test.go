package ros

import (
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

// routerState is the RouterOS side shared by every API session in a test,
// so a reconnect sees what the dropped session already applied.
type routerState struct {
	mu      sync.Mutex
	rows    []map[string]string // /ip/firewall/filter rows
	nextID  int
	dropOn  map[string]int // command -> number of sessions to drop on it
	applied []string
}

// session serves one API connection. drop closes it after (or instead of)
// executing a command, like a tunnel that stops answering mid-batch.
func (r *routerState) session(t *testing.T) net.Conn {
	server, client := net.Pipe()
	f := &fakeROS{t: t, conn: server}
	go func() {
		defer server.Close()
		for {
			words, err := f.recvSentence()
			if err != nil {
				return
			}
			r.mu.Lock()
			cmd := words[0]
			var replies [][]string
			switch {
			case cmd == "/login":
				replies = [][]string{{"!done"}}
			case cmd == "/ip/firewall/filter/add":
				row := map[string]string{}
				for _, w := range words[1:] {
					kv := strings.SplitN(strings.TrimPrefix(w, "="), "=", 2)
					if len(kv) == 2 {
						row[kv[0]] = kv[1]
					}
				}
				r.nextID++
				row[".id"] = "*" + string(rune('A'+r.nextID))
				r.rows = append(r.rows, row)
				r.applied = append(r.applied, "add "+row["comment"])
				replies = [][]string{{"!done", "=ret=" + row[".id"]}}
			case cmd == "/ip/firewall/filter/print":
				replies = nil
				for _, row := range r.rows {
					match := true
					for _, w := range words[1:] {
						if !strings.HasPrefix(w, "?") {
							continue
						}
						kv := strings.SplitN(strings.TrimPrefix(w, "?"), "=", 2)
						if len(kv) == 2 && row[kv[0]] != kv[1] {
							match = false
						}
					}
					if match {
						replies = append(replies, []string{"!re", "=.id=" + row[".id"], "=comment=" + row["comment"]})
					}
				}
				replies = append(replies, []string{"!done"})
			default:
				r.applied = append(r.applied, cmd)
				replies = [][]string{{"!done"}}
			}
			drop := r.dropOn[cmd] > 0
			if drop {
				r.dropOn[cmd]--
			}
			r.mu.Unlock()
			if drop {
				return // the command ran, the reply is lost
			}
			var buf []byte
			for _, sent := range replies {
				for _, w := range sent {
					buf = append(buf, encodeLen(len(w))...)
					buf = append(buf, w...)
				}
				buf = append(buf, 0)
			}
			if _, err := server.Write(buf); err != nil {
				return
			}
		}
	}()
	t.Cleanup(func() { _ = client.Close() })
	return client
}

func newReconnectingAPI(t *testing.T, r *routerState, failDials int) (*apiConn, *int) {
	dials := 0
	api := &apiConn{conn: r.session(t)}
	api.reopen = func() error {
		dials++
		if dials <= failDials {
			return &net.OpError{Op: "dial", Err: errTimeout{}}
		}
		api.conn = r.session(t)
		return api.login("syntropy-edge", "pw")
	}
	if err := api.login("syntropy-edge", "pw"); err != nil {
		t.Fatal(err)
	}
	return api, &dials
}

type errTimeout struct{}

func (errTimeout) Error() string { return "i/o timeout" }

func withFastReconnect(t *testing.T) {
	prevB, prevT := reconnectBackoff, opDeadline
	reconnectBackoff = func(int) time.Duration { return 0 }
	opDeadline = 300 * time.Millisecond
	t.Cleanup(func() { reconnectBackoff, opDeadline = prevB, prevT })
}

func reconnectOps() []Op {
	return []Op{
		{Menu: "/ip/firewall/filter", Action: OpAdd, Params: map[string]string{"chain": "input", "action": "accept", "connection-state": "established,related,untracked", "comment": "syntropy-input-est"}},
		{Menu: "/system/scheduler", Action: OpRemoveWhere, Match: map[string]string{"name": "syntropy-vlan-rollback"}},
		{Menu: "/ip/firewall/filter", Action: OpAdd, Params: map[string]string{"chain": "input", "action": "drop", "comment": "syntropy-input-final-drop"}},
	}
}

// A lost reply on an add: the op landed, the session dropped. The batch
// resumes on a new session, does NOT add the rule twice, and finishes.
func TestRunOpsResumesAfterDroppedSessionWithoutDuplicateAdd(t *testing.T) {
	withFastReconnect(t)
	r := &routerState{dropOn: map[string]int{"/ip/firewall/filter/add": 1}}
	api, dials := newReconnectingAPI(t, r, 0)
	res, err := runOpsConn(api, reconnectOps())
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 3 {
		t.Fatalf("want 3 results, got %+v", res)
	}
	for _, x := range res {
		if !x.OK {
			t.Fatalf("op %d failed: %s", x.Index, x.Error)
		}
	}
	if *dials != 1 || !strings.Contains(res[0].Note, "not re-added") {
		t.Fatalf("want one reconnect and a landed-add note, dials=%d note=%q", *dials, res[0].Note)
	}
	ests := 0
	for _, row := range r.rows {
		if row["comment"] == "syntropy-input-est" {
			ests++
		}
	}
	if ests != 1 {
		t.Fatalf("syntropy-input-est added %d times", ests)
	}
}

// The failing step from 2026-12-02: op 112 (scheduler remove_where) timed
// out. Now it is retried on a new session and the batch completes.
func TestRunOpsRetriesTimedOutRemoveWhere(t *testing.T) {
	withFastReconnect(t)
	r := &routerState{dropOn: map[string]int{"/system/scheduler/print": 1}}
	api, dials := newReconnectingAPI(t, r, 0)
	res, err := runOpsConn(api, reconnectOps())
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 3 || !res[1].OK || !strings.Contains(res[1].Note, "retried after reconnect 1") || *dials != 1 {
		t.Fatalf("remove_where must be retried once: dials=%d res=%+v", *dials, res)
	}
}

// A router that stays unreachable: bounded redials, then an honest failure
// that names the op and the reconnect attempts, and the batch stops.
func TestRunOpsGivesUpAfterBoundedReconnects(t *testing.T) {
	withFastReconnect(t)
	r := &routerState{dropOn: map[string]int{"/system/scheduler/print": 1}}
	api, dials := newReconnectingAPI(t, r, 99)
	res, _ := runOpsConn(api, reconnectOps())
	if *dials != maxReconnects {
		t.Fatalf("want %d redials, got %d", maxReconnects, *dials)
	}
	last := res[len(res)-1]
	if len(res) != 2 || last.OK || !strings.Contains(last.Error, "reconnect 3 failed") {
		t.Fatalf("want stop at op 1 with reconnect detail, got %+v", res)
	}
	for _, a := range r.applied {
		if a == "add syntropy-input-final-drop" {
			t.Fatal("terminal drop must not be added after an unrecovered failure")
		}
	}
}

func TestConnLostVsTrap(t *testing.T) {
	if !connLost("read tcp 10.0.0.1:51370->10.0.0.2:8728: i/o timeout") || !connLost("EOF") {
		t.Fatal("timeouts and EOF are lost sessions")
	}
	if connLost("failure: already have such entry") || connLost("no such item") {
		t.Fatal("RouterOS traps are not lost sessions")
	}
}
