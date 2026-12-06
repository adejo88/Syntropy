package ros

import (
	"encoding/json"
	"io"
	"net"
	"strings"
	"testing"
)

func TestValidateOpsAllowList(t *testing.T) {
	cases := []struct {
		name    string
		menu    string
		wantErr string
	}{
		{"pool ok", "/ip/pool", ""},
		{"bridge port ok", "/interface/bridge/port", ""},
		{"scheduler ok", "/system/scheduler", ""},
		{"reboot menu ok", "/system/reboot", ""},
		{"user forbidden", "/user", "forbidden"},
		{"file forbidden", "/file", "forbidden"},
		{"script forbidden", "/system/script", "forbidden"},
		{"tool forbidden", "/tool", "forbidden"},
		{"radius forbidden", "/radius", "forbidden"},
		{"empty menu forbidden", "", "forbidden"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateOps([]Op{{Menu: tc.menu, Action: OpAdd, Params: map[string]string{"name": "x"}}})
			if tc.wantErr == "" && err != nil {
				t.Fatalf("expected ok, got %v", err)
			}
			if tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)) {
				t.Fatalf("want err containing %q, got %v", tc.wantErr, err)
			}
		})
	}
}

func TestValidateOpsLimitsAndActions(t *testing.T) {
	if err := ValidateOps(nil); err == nil {
		t.Fatal("empty ops must fail")
	}
	many := make([]Op, MaxOps+1)
	for i := range many {
		many[i] = Op{Menu: "/ip/pool", Action: OpSet, Match: map[string]string{"name": "a"}, Params: map[string]string{"ranges": "1.2.3.4"}}
	}
	if err := ValidateOps(many); err == nil || !strings.Contains(err.Error(), "too many") {
		t.Fatalf("want too many ops, got %v", err)
	}
	if err := ValidateOps([]Op{{Menu: "/ip/pool", Action: "exec_script"}}); err == nil || !strings.Contains(err.Error(), "unsupported action") {
		t.Fatalf("want unsupported action, got %v", err)
	}
	if err := ValidateOps([]Op{{Menu: "/ip/pool", Action: OpRemoveWhere}}); err == nil || !strings.Contains(err.Error(), "requires match") {
		t.Fatalf("remove_where without match must fail, got %v", err)
	}
	if err := ValidateOps([]Op{{Menu: "/ip/pool", Action: OpSet, Match: map[string]string{"comment": "x"}, Params: map[string]string{"comment": "y"}}}); err != nil {
		t.Fatalf("valid set failed: %v", err)
	}
}

// fakeROS speaks the RouterOS binary API protocol over net.Pipe.
type fakeROS struct {
	t       *testing.T
	conn    net.Conn
	handler func(words []string) [][]string
}

func newFakeROS(t *testing.T, handler func(words []string) [][]string) net.Conn {
	server, client := net.Pipe()
	f := &fakeROS{t: t, conn: server, handler: handler}
	go func() {
		defer server.Close()
		for {
			words, err := f.recvSentence()
			if err != nil {
				return
			}
			replies := handler(words)
			// RouterOS writes !done after !trap. Reproduce that so a reader
			// that stops early fails the following command.
			if n := len(replies); n > 0 && len(replies[n-1]) > 0 && replies[n-1][0] == "!trap" {
				replies = append(replies, []string{"!done"})
			}
			var buf []byte
			for _, sent := range replies {
				for _, w := range sent {
					b := []byte(w)
					buf = append(buf, encodeLen(len(b))...)
					buf = append(buf, b...)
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

func (f *fakeROS) readLen() (int, error) {
	b := make([]byte, 1)
	if _, err := io.ReadFull(f.conn, b); err != nil {
		return 0, err
	}
	c := b[0]
	if c&0x80 == 0 {
		return int(c), nil
	}
	if c&0xC0 == 0x80 {
		b2 := make([]byte, 1)
		if _, err := io.ReadFull(f.conn, b2); err != nil {
			return 0, err
		}
		return int(c&0x3F)<<8 | int(b2[0]), nil
	}
	b2 := make([]byte, 2)
	if _, err := io.ReadFull(f.conn, b2); err != nil {
		return 0, err
	}
	return int(c&0x1F)<<16 | int(b2[0])<<8 | int(b2[1]), nil
}

func (f *fakeROS) recvSentence() ([]string, error) {
	var words []string
	for {
		l, err := f.readLen()
		if err != nil {
			return nil, err
		}
		if l == 0 {
			return words, nil
		}
		buf := make([]byte, l)
		if _, err := io.ReadFull(f.conn, buf); err != nil {
			return nil, err
		}
		words = append(words, string(buf))
	}
}

func TestRemoveWhereSkipsDynamicDNS(t *testing.T) {
	var removed [][]string
	sentinel := newFakeROS(t, func(words []string) [][]string {
		switch words[0] {
		case "/login":
			return [][]string{{"!done"}}
		case "/ip/dns/static/print":
			return [][]string{
				{"!re", "=.id=*D", "=name=login.hotspot", "=address=10.20.0.1", "=dynamic=true"},
				{"!re", "=.id=*S", "=name=login.hotspot", "=address=10.20.0.1", "=comment=syntropy-hotspot-dns", "=dynamic=false"},
				{"!done"},
			}
		case "/ip/dns/static/remove":
			removed = append(removed, words)
			for _, w := range words[1:] {
				if w == "=.id=*D" {
					return [][]string{{"!trap", "=message=failure: can't remove dynamic object"}}
				}
			}
			return [][]string{{"!done"}}
		default:
			return [][]string{{"!done"}}
		}
	})
	api := &apiConn{conn: sentinel}
	if err := api.login("syntropy-edge", "pw"); err != nil {
		t.Fatal(err)
	}
	ok, errMsg, note := execOp(api, Op{Menu: "/ip/dns/static", Action: OpRemoveWhere, Match: map[string]string{"name": "login.hotspot"}})
	if !ok || errMsg != "" {
		t.Fatalf("dynamic dns must not fail remove_where: ok=%v err=%s note=%s", ok, errMsg, note)
	}
	if len(removed) != 1 || len(removed[0]) != 2 || removed[0][1] != "=.id=*S" {
		t.Fatalf("remove should target only the static id, got %v", removed)
	}
	if !strings.Contains(note, "dynamic") {
		t.Fatalf("note should record the dynamic row left in place, got %q", note)
	}
}

func TestRemoveWhereDynamicOnlyDoesNotRemove(t *testing.T) {
	removed := false
	sentinel := newFakeROS(t, func(words []string) [][]string {
		switch words[0] {
		case "/login":
			return [][]string{{"!done"}}
		case "/ip/dns/static/print":
			return [][]string{
				{"!re", "=.id=*D", "=name=login.hotspot", "=address=10.20.0.1", "=dynamic=true"},
				{"!done"},
			}
		case "/ip/dns/static/remove":
			removed = true
			return [][]string{{"!trap", "=message=failure: can't remove dynamic object"}}
		default:
			return [][]string{{"!done"}}
		}
	})
	api := &apiConn{conn: sentinel}
	if err := api.login("syntropy-edge", "pw"); err != nil {
		t.Fatal(err)
	}
	ok, errMsg, note := execOp(api, Op{Menu: "/ip/dns/static", Action: OpRemoveWhere, Match: map[string]string{"name": "login.hotspot"}})
	if !ok || errMsg != "" {
		t.Fatalf("dynamic-only match must succeed: ok=%v err=%s note=%s", ok, errMsg, note)
	}
	if removed {
		t.Fatal("must not send /remove when every match is dynamic")
	}
	if !strings.Contains(note, "dynamic") {
		t.Fatalf("note = %q", note)
	}
}

func TestDNSStaticAddKeepsMatchingName(t *testing.T) {
	sentinel := newFakeROS(t, func(words []string) [][]string {
		switch words[0] {
		case "/login":
			return [][]string{{"!done"}}
		case "/ip/dns/static/add":
			return [][]string{{"!trap", "=message=failure: already have such name"}}
		case "/ip/dns/static/print":
			return [][]string{
				{"!re", "=.id=*D", "=name=login.hotspot", "=address=10.20.0.1", "=dynamic=true"},
				{"!done"},
			}
		default:
			return [][]string{{"!done"}}
		}
	})
	api := &apiConn{conn: sentinel}
	if err := api.login("syntropy-edge", "pw"); err != nil {
		t.Fatal(err)
	}
	ok, errMsg, note := execOp(api, Op{Menu: "/ip/dns/static", Action: OpAdd, Params: map[string]string{
		"name": "login.hotspot", "address": "10.20.0.1", "comment": "syntropy-hotspot-dns",
	}})
	if !ok || errMsg != "" {
		t.Fatalf("same name and address must count as applied: ok=%v err=%s note=%s", ok, errMsg, note)
	}
	if note == "" {
		t.Fatal("expected a note that the existing name was left in place")
	}
}

func TestDNSStaticAddRejectsDifferentAddress(t *testing.T) {
	sentinel := newFakeROS(t, func(words []string) [][]string {
		switch words[0] {
		case "/login":
			return [][]string{{"!done"}}
		case "/ip/dns/static/add":
			return [][]string{{"!trap", "=message=failure: already have such name"}}
		case "/ip/dns/static/print":
			return [][]string{
				{"!re", "=.id=*D", "=name=login.hotspot", "=address=10.10.0.1", "=dynamic=true"},
				{"!done"},
			}
		default:
			return [][]string{{"!done"}}
		}
	})
	api := &apiConn{conn: sentinel}
	if err := api.login("syntropy-edge", "pw"); err != nil {
		t.Fatal(err)
	}
	ok, errMsg, _ := execOp(api, Op{Menu: "/ip/dns/static", Action: OpAdd, Params: map[string]string{
		"name": "login.hotspot", "address": "10.20.0.1", "comment": "syntropy-hotspot-dns",
	}})
	if ok || !strings.Contains(errMsg, "10.10.0.1") {
		t.Fatalf("wrong address must still fail: ok=%v err=%s", ok, errMsg)
	}
}

func TestEnsureNamedAdminCreatesAndUpdates(t *testing.T) {
	var added, updated bool
	prints := 0
	sentinel := newFakeROS(t, func(words []string) [][]string {
		switch words[0] {
		case "/login":
			return [][]string{{"!done"}}
		case "/user/print":
			prints++
			if prints == 1 {
				return [][]string{{"!done"}}
			}
			return [][]string{{"!re", "=.id=*U", "=name=synops-fa5e0c6f", "=group=full"}, {"!done"}}
		case "/user/add":
			added = true
			blob := strings.Join(words, " ")
			if !strings.Contains(blob, "=name=synops-fa5e0c6f") || !strings.Contains(blob, "=password=secret-value") || !strings.Contains(blob, "=group=full") || !strings.Contains(blob, "=comment=syntropy-admin") {
				return [][]string{{"!trap", "=message=bad add"}}
			}
			return [][]string{{"!done"}}
		case "/user/set":
			updated = true
			blob := strings.Join(words, " ")
			if !strings.Contains(blob, "=.id=*U") || !strings.Contains(blob, "=password=secret-value") || !strings.Contains(blob, "=disabled=no") {
				return [][]string{{"!trap", "=message=bad set"}}
			}
			return [][]string{{"!done"}}
		default:
			return [][]string{{"!done"}}
		}
	})
	api := &apiConn{conn: sentinel}
	if err := api.login("syntropy-edge", "pw"); err != nil {
		t.Fatal(err)
	}
	op := Op{Menu: "/user", Action: OpEnsureNamedAdmin, Params: map[string]string{"name": "synops-fa5e0c6f", "password": "secret-value"}}
	ok, errMsg, note := execOp(api, op)
	if !ok || errMsg != "" || !added || strings.Contains(note, "secret-value") {
		t.Fatalf("create: ok=%v err=%s note=%q added=%v", ok, errMsg, note, added)
	}
	ok, errMsg, note = execOp(api, op)
	if !ok || errMsg != "" || !updated || strings.Contains(note, "secret-value") {
		t.Fatalf("update: ok=%v err=%s note=%q", ok, errMsg, note)
	}
}

func TestValidateEnsureNamedAdmin(t *testing.T) {
	ok := Op{Menu: "/user", Action: OpEnsureNamedAdmin, Params: map[string]string{"name": "synops-fa5e0c6f", "password": "secret-value"}}
	if err := ValidateOps([]Op{ok}); err != nil {
		t.Fatal(err)
	}
	bad := []Op{
		{Menu: "/user", Action: OpAdd, Params: map[string]string{"name": "synops-fa5e0c6f"}},
		{Menu: "/user", Action: OpEnsureNamedAdmin, Params: map[string]string{"name": "admin", "password": "x"}},
		{Menu: "/user", Action: OpEnsureNamedAdmin, Params: map[string]string{"name": "synops-fa5e0c6f"}},
	}
	for _, op := range bad {
		if err := ValidateOps([]Op{op}); err == nil {
			t.Fatalf("accepted %#v", op)
		}
	}
}

func TestClientRunOpsFakeConn(t *testing.T) {
	var got [][]string
	sentinel := newFakeROS(t, func(words []string) [][]string {
		got = append(got, words)
		first := words[0]
		switch {
		case first == "/login":
			return [][]string{{"!done"}}
		case first == "/ip/pool/print":
			return [][]string{{"!re", "=.id=*A", "=name=hs-pool"}, {"!done"}}
		case first == "/ip/hotspot/walled-garden/ip/print":
			return [][]string{{"!re", "=.id=*B", "=comment=syntropy-hs-self"}, {"!done"}}
		case first == "/ip/hotspot/walled-garden/ip/remove":
			return [][]string{{"!done"}}
		case strings.HasPrefix(first, "/ip/pool/set"):
			if !strings.Contains(words[1], "=.id=*A") {
				return [][]string{{"!trap", "=message=no such item"}}
			}
			return [][]string{{"!done"}}
		default:
			return [][]string{{"!done"}}
		}
	})
	// Bypass dial by using apiConn directly against the pipe.
	api := &apiConn{conn: sentinel}
	if err := api.login("syntropy-edge", "pw"); err != nil {
		t.Fatalf("login: %v", err)
	}
	before := len(got)
	ok, errMsg, note := execOp(api, Op{Menu: "/ip/hotspot/walled-garden/ip", Action: OpRemoveWhere, Match: map[string]string{"comment": "syntropy-hs-self"}})
	if !ok || errMsg != "" {
		t.Fatalf("remove_where should pass: %v %s", ok, errMsg)
	}
	ok, errMsg, note = execOp(api, Op{Menu: "/ip/pool", Action: OpAdd, Params: map[string]string{"name": "hs-pool", "ranges": "10.10.0.10-10.10.0.250"}})
	if !ok || errMsg != "" {
		t.Fatalf("add should pass: %v %s", ok, errMsg)
	}
	ok, errMsg, note = execOp(api, Op{Menu: "/ip/pool", Action: OpSet, Match: map[string]string{"name": "hs-pool"}, Params: map[string]string{"ranges": "10.10.0.10-10.10.0.250"}})
	if !ok || errMsg != "" || note != "" {
		t.Fatalf("find-then-set should pass: %v %s %s", ok, errMsg, note)
	}
	// Verify sentence shapes: remove does print(?query) then remove(.id=…);
	// set does print(?query) then set(.id=…).
	newSents := got[before:]
	pr := newSents[0]
	if pr[0] != "/ip/hotspot/walled-garden/ip/print" || pr[1] != "?comment=syntropy-hs-self" {
		t.Fatalf("remove print sentence wrong: %v", pr)
	}
	rm := newSents[1]
	if rm[0] != "/ip/hotspot/walled-garden/ip/remove" || rm[1] != "=.id=*B" {
		t.Fatalf("remove-by-id sentence wrong: %v", rm)
	}
	add := newSents[2]
	if add[0] != "/ip/pool/add" || add[1] != "=name=hs-pool" || add[2] != "=ranges=10.10.0.10-10.10.0.250" {
		t.Fatalf("add sentence wrong: %v", add)
	}
	pr2 := newSents[3]
	if pr2[0] != "/ip/pool/print" || pr2[1] != "?name=hs-pool" {
		t.Fatalf("set print sentence wrong: %v", pr2)
	}
	st := newSents[4]
	if st[0] != "/ip/pool/set" || st[1] != "=.id=*A" {
		t.Fatalf("set-by-id sentence wrong: %v", st)
	}
}

func TestTrapDoneIsNotReadByNextCommand(t *testing.T) {
	step := 0
	sentinel := newFakeROS(t, func(words []string) [][]string {
		step++
		switch words[0] {
		case "/login":
			return [][]string{{"!done"}}
		case "/interface/bridge/port/add":
			return [][]string{{"!trap", "=message=no such item (4)"}}
		case "/ip/address/print":
			return [][]string{{"!re", "=.id=*A", "=address=10.10.0.1/24"}, {"!done"}}
		case "/ip/address/set":
			return [][]string{{"!done"}}
		default:
			t.Fatalf("unexpected sentence %v after step %d", words, step)
			return nil
		}
	})
	api := &apiConn{conn: sentinel}
	if err := api.login("u", "p"); err != nil {
		t.Fatalf("login: %v", err)
	}
	ok, errMsg, _ := execOp(api, Op{Menu: "/interface/bridge/port", Action: OpAdd, Params: map[string]string{"interface": "ether2", "bridge": "bridge-syntropy-hs"}})
	if ok || !strings.Contains(errMsg, "no such item") {
		t.Fatalf("port add must surface its own trap: ok=%v err=%q", ok, errMsg)
	}
	ok, errMsg, note := execOp(api, Op{
		Menu: "/ip/address", Action: OpSet,
		Match:  map[string]string{"comment": "syntropy-hs-gateway"},
		Params: map[string]string{"address": "10.10.0.1/24"},
	})
	if !ok || note != "" || errMsg != "" {
		t.Fatalf("address set must see its own row, not the port trap: ok=%v err=%q note=%q", ok, errMsg, note)
	}
}

func TestExecOpAddAlreadyPresentIsSuccess(t *testing.T) {
	for _, msg := range []string{
		"failure: already have interface with such name",
		"failure: already have interface with name bridge-syntropy-hs (/interface/bridge/add)",
		"failure: device already added as bridge port",
		"failure: already exists",
	} {
		sentinel := newFakeROS(t, func(words []string) [][]string {
			switch words[0] {
			case "/login":
				return [][]string{{"!done"}}
			default:
				return [][]string{{"!trap", "=message=" + msg}}
			}
		})
		api := &apiConn{conn: sentinel}
		if err := api.login("u", "p"); err != nil {
			t.Fatalf("login: %v", err)
		}
		ok, errMsg, note := execOp(api, Op{Menu: "/interface/bridge", Action: OpAdd, Params: map[string]string{"name": "bridge-syntropy-hs"}})
		if !ok || errMsg != "" || note == "" {
			t.Fatalf("%q must converge: ok=%v err=%q note=%q", msg, ok, errMsg, note)
		}
	}
}

func TestExecOpAddNoSuchItemStillFails(t *testing.T) {
	sentinel := newFakeROS(t, func(words []string) [][]string {
		switch words[0] {
		case "/login":
			return [][]string{{"!done"}}
		default:
			return [][]string{{"!trap", "=message=no such item (4)"}}
		}
	})
	api := &apiConn{conn: sentinel}
	if err := api.login("u", "p"); err != nil {
		t.Fatalf("login: %v", err)
	}
	ok, errMsg, _ := execOp(api, Op{Menu: "/ip/address", Action: OpAdd, Params: map[string]string{"address": "10.10.0.1/24", "interface": "vlan-syntropy-hs"}})
	if ok || !strings.Contains(errMsg, "no such item") {
		t.Fatalf("missing interface must still fail the add: ok=%v err=%q", ok, errMsg)
	}
}

func TestExecOpTrapMapsToFailure(t *testing.T) {
	sentinel := newFakeROS(t, func(words []string) [][]string {
		switch words[0] {
		case "/login":
			return [][]string{{"!done"}}
		default:
			return [][]string{{"!trap", "=message=no such item"}}
		}
	})
	api := &apiConn{conn: sentinel}
	if err := api.login("u", "p"); err != nil {
		t.Fatalf("login: %v", err)
	}
	ok, errMsg, _ := execOp(api, Op{Menu: "/ip/firewall/filter", Action: OpRemoveWhere, Match: map[string]string{"comment": "syntropy-x"}})
	if ok || !strings.Contains(errMsg, "no such item") {
		t.Fatalf("!trap must map to failure with message, got ok=%v err=%q", ok, errMsg)
	}
}

func TestExecOpSetPrintTrapIsNotASkip(t *testing.T) {
	sentinel := newFakeROS(t, func(words []string) [][]string {
		switch words[0] {
		case "/login":
			return [][]string{{"!done"}}
		case "/interface/bridge/print":
			return [][]string{{"!trap", "=message=not enough permissions (9)"}}
		default:
			t.Fatalf("set must not run after a print trap: %v", words)
			return nil
		}
	})
	api := &apiConn{conn: sentinel}
	if err := api.login("u", "p"); err != nil {
		t.Fatalf("login: %v", err)
	}
	ok, errMsg, note := execOp(api, Op{
		Menu: "/interface/bridge", Action: OpSet,
		Match:  map[string]string{"name": "bridge-syntropy-hs"},
		Params: map[string]string{"arp": "enabled"},
	})
	if ok || !strings.Contains(errMsg, "not enough permissions") {
		t.Fatalf("print trap must fail the set, got ok=%v err=%q note=%q", ok, errMsg, note)
	}
}

func TestExecOpPrintTrapIsNotAnEmptySkip(t *testing.T) {
	cases := []Op{
		{Action: OpDisconnectSession, Params: map[string]string{"user": "ada"}},
		{Menu: "/user", Action: OpDisableFactoryAdmin},
	}
	for _, op := range cases {
		sentinel := newFakeROS(t, func(words []string) [][]string {
			switch words[0] {
			case "/login":
				return [][]string{{"!done"}}
			case "/ip/hotspot/active/print", "/user/print":
				return [][]string{{"!trap", "=message=not enough permissions (9)"}}
			default:
				t.Fatalf("%s must not continue after a print trap: %v", op.Action, words)
				return nil
			}
		})
		api := &apiConn{conn: sentinel}
		if err := api.login("u", "p"); err != nil {
			t.Fatalf("login: %v", err)
		}
		ok, errMsg, note := execOp(api, op)
		if ok || !strings.Contains(errMsg, "not enough permissions") {
			t.Fatalf("%s print trap must fail, got ok=%v err=%q note=%q", op.Action, ok, errMsg, note)
		}
	}
}

func TestExecOpSetNoMatchSkips(t *testing.T) {
	printed := false
	sentinel := newFakeROS(t, func(words []string) [][]string {
		switch words[0] {
		case "/login":
			return [][]string{{"!done"}}
		case "/interface/wireless/print":
			printed = true
			return [][]string{{"!done"}} // no rows
		default:
			t.Fatalf("unexpected call after empty print: %v", words)
			return nil
		}
	})
	api := &apiConn{conn: sentinel}
	if err := api.login("u", "p"); err != nil {
		t.Fatalf("login: %v", err)
	}
	ok, errMsg, note := execOp(api, Op{Menu: "/interface/wireless", Action: OpSet, Match: map[string]string{"default-name": "wlan1"}, Params: map[string]string{"mode": "ap-bridge"}})
	if !ok || errMsg != "" || note == "" {
		t.Fatalf("set with no match must soft-skip: ok=%v err=%q note=%q (printed=%v)", ok, errMsg, note, printed)
	}
}

func TestRunOpsStopsOnFirstFailure(t *testing.T) {
	sentinel := newFakeROS(t, func(words []string) [][]string {
		switch words[0] {
		case "/login":
			return [][]string{{"!done"}}
		case "/ip/pool/add":
			return [][]string{{"!trap", "=message=failure"}}
		default:
			return [][]string{{"!done"}}
		}
	})
	api := &apiConn{conn: sentinel}
	if err := api.login("u", "p"); err != nil {
		t.Fatalf("login: %v", err)
	}
	results, err := runOpsConn(api, []Op{
		{Menu: "/interface/bridge", Action: OpAdd, Params: map[string]string{"name": "b"}},
		{Menu: "/ip/pool", Action: OpAdd, Params: map[string]string{"name": "p"}},
		{Menu: "/ip/dns/static", Action: OpAdd, Params: map[string]string{"name": "d"}},
	})
	if err != nil {
		t.Fatalf("runOpsConn: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("stop on first failure: got %d results", len(results))
	}
	if results[1].OK || !strings.Contains(results[1].Error, "failure") {
		t.Fatalf("second op must carry the trap error: %+v", results[1])
	}
}

func TestRunOpsOptionalTrapContinuesBatch(t *testing.T) {
	sentinel := newFakeROS(t, func(words []string) [][]string {
		switch words[0] {
		case "/login":
			return [][]string{{"!done"}}
		case "/interface/bridge/port/add":
			return [][]string{{"!trap", "=message=no such interface"}}
		default:
			return [][]string{{"!done"}}
		}
	})
	api := &apiConn{conn: sentinel}
	if err := api.login("u", "p"); err != nil {
		t.Fatalf("login: %v", err)
	}
	results, err := runOpsConn(api, []Op{
		{Menu: "/interface/bridge/port", Action: OpAdd, Optional: true,
			Params: map[string]string{"bridge": "b", "interface": "wifi2"}},
		{Menu: "/system/ntp/client", Action: OpSet, Params: map[string]string{"enabled": "yes"}},
	})
	if err != nil {
		t.Fatalf("runOpsConn: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("optional trap must not stop the batch: %+v", results)
	}
	if !results[0].OK || results[0].Note == "" {
		t.Fatalf("optional op must be ok with note: %+v", results[0])
	}
	if !results[1].OK || results[1].Note != "" {
		t.Fatalf("subsequent op must run clean: %+v", results[1])
	}
}

func TestOpResultJSONShape(t *testing.T) {
	b, _ := json.Marshal(OpResult{Index: 3, Menu: "/ip/pool", Action: OpAdd, OK: false, Error: "boom"})
	if !strings.Contains(string(b), `"index":3`) || !strings.Contains(string(b), `"ok":false`) {
		t.Fatalf("json shape mismatch: %s", b)
	}
}

// RB-07: the hardening-pack menus are reachable; RB-08: /user stays closed
// except through the guarded disable_factory_admin action.
func TestValidateOpsHardeningMenusAndGuardedAdmin(t *testing.T) {
	for _, menu := range []string{"/ip/service", "/ip/settings", "/tool/romon", "/ip/proxy", "/ip/socks", "/ip/upnp", "/system/logging", "/system/logging/action"} {
		if err := ValidateOps([]Op{{Menu: menu, Action: OpSet, Params: map[string]string{"enabled": "no"}}}); err != nil {
			t.Errorf("hardening menu %s rejected: %v", menu, err)
		}
	}
	if err := ValidateOps([]Op{{Menu: "/user", Action: OpAdd, Params: map[string]string{"name": "x"}}}); err == nil {
		t.Error("/user add must stay forbidden")
	}
	if err := ValidateOps([]Op{{Menu: "/user", Action: OpDisableFactoryAdmin}}); err != nil {
		t.Errorf("guarded disable_factory_admin rejected: %v", err)
	}
	if err := ValidateOps([]Op{{Menu: "/user", Action: OpDisableFactoryAdmin, Params: map[string]string{"x": "y"}}}); err == nil {
		t.Error("guarded action must refuse params")
	}
}

func TestEnsureCoASourceIsTheOnlyRadiusWrite(t *testing.T) {
	if err := ValidateOps([]Op{{Menu: "/radius", Action: OpAdd, Params: map[string]string{"address": "10.0.0.1"}}}); err == nil {
		t.Fatal("/radius add must stay forbidden")
	}
	if err := ValidateOps([]Op{{Menu: "/radius", Action: OpEnsureCoASource, Params: map[string]string{"address": "10.0.0.1", "secret": "s3cret"}}}); err != nil {
		t.Fatal(err)
	}
	var got [][]string
	sentinel := newFakeROS(t, func(words []string) [][]string {
		got = append(got, words)
		switch words[0] {
		case "/login":
			return [][]string{{"!done"}}
		case "/user/group/print":
			return [][]string{{"!re", "=.id=*G", "=name=syntropy-edge"}, {"!done"}}
		case "/ip/firewall/filter/print":
			joined := strings.Join(words, " ")
			if strings.Contains(joined, "syntropy-coa-in") {
				return [][]string{{"!re", "=.id=*F", "=comment=syntropy-coa-in", "=src-address=10.0.0.1", "=in-interface=wg-syntropy", "=dst-port=1700,3799", "=secret=s3cret"}, {"!done"}}
			}
			if strings.Contains(joined, ".proplist") {
				return [][]string{
					{"!re", "=.id=*D", "=chain=input", "=comment=syntropy-mgmt-wg", "=dynamic=false"},
					{"!re", "=.id=*F", "=chain=input", "=comment=syntropy-coa-in", "=dynamic=false"},
					{"!done"},
				}
			}
			return [][]string{{"!done"}}
		case "/radius/print":
			return [][]string{{"!re", "=.id=*C", "=address=10.0.0.1", "=service=login", "=comment=syntropy-coa-source", "=secret=s3cret"}, {"!done"}}
		case "/radius/incoming/print":
			return [][]string{{"!re", "=accept=true", "=port=3799"}, {"!done"}}
		default:
			return [][]string{{"!done"}}
		}
	})
	api := &apiConn{conn: sentinel}
	if err := api.login("u", "p"); err != nil {
		t.Fatalf("login: %v", err)
	}
	ok, errMsg, note := execOp(api, Op{
		Menu: "/radius", Action: OpEnsureCoASource,
		Params: map[string]string{"address": "10.0.0.1", "secret": "s3cret"},
	})
	if !ok || errMsg != "" {
		t.Fatalf("ensure: ok=%v err=%s", ok, errMsg)
	}
	if !strings.Contains(note, "coa accept before syntropy-mgmt-wg") || !strings.Contains(note, "rows=2") {
		t.Fatalf("note %q", note)
	}
	if !strings.Contains(note, "incoming=true/3799/") || !strings.Contains(note, "10.0.0.1/login/syntropy-coa-source") || !strings.Contains(note, "10.0.0.1/wg-syntropy/1700,3799") {
		t.Fatalf("observe note %q", note)
	}
	if strings.Contains(note, "s3cret") || strings.Contains(note, "secret") {
		t.Fatalf("observe note leaked a secret: %q", note)
	}
	want := []string{
		"/ip/firewall/filter/print", "/ip/firewall/filter/remove",
		"/ip/firewall/filter/add", "/ip/firewall/filter/print",
		"/ip/firewall/filter/print", "/ip/firewall/filter/move",
		"/user/group/print", "/user/group/set",
		"/radius/incoming/set", "/radius/incoming/set", "/radius/print", "/radius/remove", "/radius/add",
	}
	if len(got) < 1+len(want) {
		t.Fatalf("sentences: %v", got)
	}
	for i, name := range want {
		if got[i+1][0] != name {
			t.Fatalf("sentence %d: got %v want %s", i, got[i+1], name)
		}
	}
	set := strings.Join(got[8], " ")
	if !strings.Contains(set, "=policy="+edgeGroupPolicy) {
		t.Fatalf("group set: %v", got[8])
	}
	fw := strings.Join(got[3], " ")
	if strings.Contains(fw, "place-before") || !strings.Contains(fw, "=comment=syntropy-coa-in") || !strings.Contains(fw, "=dst-port=1700,3799") {
		t.Fatalf("firewall add: %v", got[3])
	}
	move := strings.Join(got[6], " ")
	if !strings.Contains(move, "=numbers=*F") || !strings.Contains(move, "=destination=*D") {
		t.Fatalf("firewall move: %v", got[6])
	}
	add := got[1+len(want)-1]
	joined := strings.Join(add, " ")
	if !strings.Contains(joined, "=address=10.0.0.1") || !strings.Contains(joined, "=service=login") || !strings.Contains(joined, "=comment=syntropy-coa-source") {
		t.Fatalf("add sentence: %v", add)
	}
	if strings.Contains(joined, "hotspot") {
		t.Fatal("coa source must not register a hotspot auth server")
	}
	if got := redact("failure s3cret", "s3cret"); got != "failure [redacted]" {
		t.Fatalf("redact: %s", got)
	}
}

func TestEnsureCoASourceFailsWhenTheClientIsNotVisible(t *testing.T) {
	sentinel := newFakeROS(t, func(words []string) [][]string {
		switch words[0] {
		case "/login":
			return [][]string{{"!done"}}
		case "/user/group/print":
			return [][]string{{"!re", "=.id=*G", "=name=syntropy-edge", "=policy=read,write,api"}, {"!done"}}
		case "/user/group/set":
			return [][]string{{"!trap", "=message=not enough permissions (9)"}}
		case "/ip/firewall/filter/print":
			joined := strings.Join(words, " ")
			if strings.Contains(joined, "syntropy-coa-in") {
				return [][]string{{"!re", "=.id=*F", "=comment=syntropy-coa-in", "=chain=input"}, {"!done"}}
			}
			return [][]string{{"!re", "=.id=*D", "=chain=input", "=comment=syntropy-mgmt-wg"}, {"!done"}}
		case "/radius/incoming/print":
			return [][]string{{"!trap", "=message=not enough permissions (9)"}}
		case "/radius/print":
			return [][]string{{"!done"}}
		case "/user/print":
			return [][]string{{"!re", "=name=admin", "=group=full", "=disabled=false", "=comment="}, {"!re", "=name=hidden", "=group=full", "=disabled=false", "=comment=syntropy-admin"}, {"!done"}}
		default:
			return [][]string{{"!done"}}
		}
	})
	api := &apiConn{conn: sentinel}
	if err := api.login("u", "p"); err != nil {
		t.Fatal(err)
	}
	ok, errMsg, note := execOp(api, Op{
		Menu: "/radius", Action: OpEnsureCoASource,
		Params: map[string]string{"address": "10.0.0.1", "secret": "s3cret"},
	})
	if ok || note != "" {
		t.Fatalf("hidden client must fail: ok=%v note=%q err=%q", ok, note, errMsg)
	}
	if !strings.Contains(errMsg, "not enough permissions") || !strings.Contains(errMsg, "named-admin=full/false") || !strings.Contains(errMsg, "factory-admin=full/false") {
		t.Fatalf("diagnostic: %s", errMsg)
	}
	if strings.Contains(errMsg, "s3cret") || strings.Contains(errMsg, "hidden") {
		t.Fatalf("diagnostic leaked account material: %s", errMsg)
	}
}

func TestPolicyGrantsRequiresTheBareFlag(t *testing.T) {
	list := "read,write,!password,sensitive"
	if !policyGrants(list, "read") || !policyGrants(list, "sensitive") {
		t.Fatal("positive flags must match")
	}
	if policyGrants(list, "password") || policyGrants(list, "api") {
		t.Fatal("revoked and missing flags must not match")
	}
}

func TestRenamedParamRetry(t *testing.T) {
	out, ok := renamedParamRetry([]string{"=available-from=10.66.0.0/24"}, "failure: unknown parameter available-from (/ip/service/set)")
	if !ok || out[0] != "=address=10.66.0.0/24" {
		t.Fatalf("got %v %v", out, ok)
	}
	if _, ok := renamedParamRetry([]string{"=foo=1"}, "unknown parameter foo"); ok {
		t.Fatal("unknown alias must not retry")
	}
	if _, ok := renamedParamRetry([]string{"=available-from=x"}, "no such item"); ok {
		t.Fatal("other traps must not retry")
	}
}

func TestExecOpSetRetriesLegacyAddress(t *testing.T) {
	var sets [][]string
	f := newFakeROS(t, func(words []string) [][]string {
		switch words[0] {
		case "/login":
			return [][]string{{"!done"}}
		case "/ip/service/print":
			return [][]string{{"!re", "=.id=*1"}, {"!done"}}
		case "/ip/service/set":
			sets = append(sets, words)
			for _, w := range words {
				if strings.HasPrefix(w, "=available-from=") {
					return [][]string{{"!trap", "=message=unknown parameter available-from"}}
				}
			}
			return [][]string{{"!done"}}
		}
		return [][]string{{"!done"}}
	})
	api := &apiConn{conn: f}
	if err := api.login("u", "p"); err != nil {
		t.Fatal(err)
	}
	ok, errMsg, _ := execOp(api, Op{Menu: "/ip/service", Action: OpSet, Match: map[string]string{"name": "api"}, Params: map[string]string{"available-from": "10.66.0.0/24"}})
	if !ok || errMsg != "" || len(sets) != 2 {
		t.Fatalf("ok=%v err=%q sets=%v", ok, errMsg, sets)
	}
}

func TestAlignTunnelRadiusPorts(t *testing.T) {
	var sets [][]string
	f := newFakeROS(t, func(words []string) [][]string {
		switch words[0] {
		case "/radius/print":
			return [][]string{
				{"!re", "=.id=*1", "=address=10.0.0.1", "=authentication-port=1812", "=accounting-port=1823"},
				{"!re", "=.id=*2", "=address=192.168.1.177", "=authentication-port=1822", "=accounting-port=1823"},
				{"!re", "=.id=*3", "=address=10.0.0.1", "=authentication-port=1812", "=accounting-port=1813"},
				{"!done"}}
		case "/radius/set":
			sets = append(sets, words)
		}
		return [][]string{{"!done"}}
	})
	api := &apiConn{conn: f}
	if note := alignTunnelRadiusPorts(api, "10.0.0.1"); note != "radius-ports=fixed:1" {
		t.Fatalf("note=%q", note)
	}
	if len(sets) != 1 || sets[0][1] != "=.id=*1" {
		t.Fatalf("sets=%v", sets)
	}
	for _, w := range sets[0] {
		if strings.HasPrefix(w, "=secret=") {
			t.Fatal("must not touch secret")
		}
	}
}
