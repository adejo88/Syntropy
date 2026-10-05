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
