package ros

import (
	"fmt"
	"net"
	"sort"
	"strings"
	"time"
)

// Op mirrors fleet.ConfigOp in services/api (JSON contract — keep in sync).
// Typed structured ops only: no arbitrary script execution.
type Op struct {
	Menu   string            `json:"menu"`   // allow-list key, e.g. "/ip/hotspot/server"
	Action string            `json:"action"` // remove_where | add | set | reboot
	Match  map[string]string `json:"match,omitempty"`
	Params map[string]string `json:"params,omitempty"`
	// Optional mirrors fleet's on-error={} semantics: a router-side trap is
	// downgraded to a note and does not stop the batch.
	Optional bool `json:"optional,omitempty"`
}

// Op actions.
const (
	OpRemoveWhere = "remove_where"
	OpAdd         = "add"
	OpSet         = "set"
	OpReboot      = "reboot"
	// OpDisableFactoryAdmin is a guarded special action (RB-08): hub-agent runs
	// exactly `/user set [find name=admin] disabled=yes` and refuses every
	// other /user op. Mirrors fleet.OpActionDisableFactoryAdmin.
	OpDisableFactoryAdmin = "disable_factory_admin"
	// OpDisconnectSession is a guarded special action (CoA fallback): hub-agent
	// removes the hotspot active session for Params["user"] — used when RADIUS
	// CoA Disconnect gets no ACK (device-verified 2026-10-05: RouterOS 7.24
	// silently drops CoA for sessions whose acct-session-id it does not
	// recognize). Mirrors fleet.OpActionDisconnectSession.
	OpDisconnectSession = "disconnect_session"
)

// Exec limits (plan §Wire): max 200 ops / 256 KiB body / 8s per-op timeout.
const (
	MaxOps       = 200
	MaxExecBody  = 256 << 10
	perOpTimeout = 8 * time.Second
)

// allowedMenus is the deny-by-default execution menu. Everything else
// (esp. /user, /file, /system/script, /tool) is rejected with MENU_FORBIDDEN.
var allowedMenus = map[string]struct{}{
	"/ip/pool":                              {},
	"/ip/address":                           {},
	"/ip/dhcp-server/network":               {},
	"/ip/dhcp-server/option":                {},
	"/ip/dhcp-server":                       {},
	"/ip/hotspot":                           {},
	"/ip/hotspot/profile":                   {},
	"/ip/hotspot/user-profile":              {},
	"/ip/hotspot/walled-garden":             {},
	"/ip/hotspot/walled-garden/ip":          {},
	"/ip/hotspot/ip-binding":                {},
	"/ip/firewall/filter":                   {},
	"/ip/firewall/nat":                      {},
	"/ip/firewall/address-list":             {},
	"/ip/firewall/mangle":                   {},
	"/ip/dns/static":                        {},
	"/interface/bridge":                     {},
	"/interface/bridge/port":                {},
	"/interface/wireless":                   {},
	"/interface/wireless/security-profiles": {},
	"/interface/wifi":                       {},
	"/interface/wifi/security-profiles":     {},
	"/interface/wifi/security":              {},
	"/interface/wifi/configuration":         {},
	"/interface/list":                       {},
	"/interface/list/member":                {},
	"/interface/pppoe-server/server":        {},
	"/ppp/profile":                          {},
	"/ppp/pppoe-server":                     {},
	"/system/scheduler":                     {},
	"/system/graphing/resource":             {},
	"/system/ntp/client":                    {},
	"/system/identity":                      {},
	"/system/reboot":                        {},
	// Hardening-pack menus (RB-07). Set-only hardening surfaces; /user stays
	// out of this list on purpose — it is reachable only through the guarded
	// OpDisableFactoryAdmin action below.
	"/ip/service":            {},
	"/ip/settings":           {},
	"/tool/romon":            {},
	"/ip/proxy":              {},
	"/ip/socks":              {},
	"/ip/upnp":               {},
	"/system/logging":        {},
	"/system/logging/action": {},
	// Device-verified 2026-10-04: the base pack also touches these, and the
	// first real auto-push failed op 12 (/ip/ssh strong-crypto) with
	// MENU_FORBIDDEN without them.
	"/ip/ssh":                         {},
	"/tool/mac-server":                {},
	"/tool/mac-server/mac-winbox":     {},
	"/tool/mac-server/ping":           {},
	"/ip/neighbor/discovery-settings": {},
	"/tool/bandwidth-server":          {},
	"/ip/cloud":                       {},
	"/radius/incoming":                {},
}

// OpResult is the honest per-op outcome.
type OpResult struct {
	Index  int    `json:"index"`
	Menu   string `json:"menu,omitempty"`
	Action string `json:"action,omitempty"`
	OK     bool   `json:"ok"`
	Error  string `json:"error,omitempty"`
	Note   string `json:"note,omitempty"`
}

// ValidateOps enforces limits + allow-list + known actions up front so a bad
// batch never partially executes.
func ValidateOps(ops []Op) error {
	if len(ops) == 0 {
		return fmt.Errorf("ops required")
	}
	if len(ops) > MaxOps {
		return fmt.Errorf("too many ops: %d (max %d)", len(ops), MaxOps)
	}
	for i, op := range ops {
		if op.Action == OpDisconnectSession {
			// CoA fallback (RB bench): the ONLY way to touch
			// /ip/hotspot/active through the push plane.
			if op.Menu != "/ip/hotspot/active" || len(op.Params) != 1 || op.Params["user"] == "" {
				return fmt.Errorf("op %d: disconnect_session requires params.user", i)
			}
			continue
		}
		if op.Action == OpDisableFactoryAdmin {
			// RB-08: the ONLY way to touch /user through the push plane.
			if op.Menu != "/user" || len(op.Match) != 0 || len(op.Params) != 0 {
				return fmt.Errorf("op %d: disable_factory_admin takes no match/params", i)
			}
			continue
		}
		if _, ok := allowedMenus[op.Menu]; !ok {
			return fmt.Errorf("op %d: menu %q forbidden", i, op.Menu)
		}
		switch op.Action {
		case OpReboot:
			// no params/match needed
		case OpRemoveWhere:
			if len(op.Match) == 0 {
				return fmt.Errorf("op %d: remove_where requires match", i)
			}
		case OpAdd:
			if len(op.Params) == 0 {
				return fmt.Errorf("op %d: add requires params", i)
			}
		case OpSet:
			if len(op.Params) == 0 {
				return fmt.Errorf("op %d: set requires params", i)
			}
		default:
			return fmt.Errorf("op %d: unsupported action %q", i, op.Action)
		}
		for k := range op.Match {
			if strings.ContainsAny(k, " \t\n\"=") || strings.ContainsAny(op.Match[k], "\"\n") {
				return fmt.Errorf("op %d: invalid match key/value", i)
			}
		}
		for k := range op.Params {
			if strings.ContainsAny(k, " \t\n\"=") {
				return fmt.Errorf("op %d: invalid param key", i)
			}
		}
	}
	return nil
}

// RunOps dials the RouterOS API once, logs in once, and executes ops
// sequentially, stopping at the first failure (partial-apply reported honestly).
// A `set` with a match that matches nothing is reported as OK with a note —
// mirroring the zero-touch `:do {...} on-error={}` convergence semantics.
func (c Client) RunOps(ops []Op) ([]OpResult, error) {
	if c.Addr == "" {
		return nil, fmt.Errorf("ros api: address required")
	}
	user := c.User
	if user == "" {
		user = "admin"
	}
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = perOpTimeout
	}
	conn, err := net.DialTimeout("tcp", c.Addr, timeout)
	if err != nil {
		return nil, fmt.Errorf("ros dial: %w", err)
	}
	defer conn.Close()
	api := &apiConn{conn: conn}
	if err := api.login(user, c.Pass); err != nil {
		return nil, err
	}
	return runOpsConn(api, ops)
}

func runOpsConn(api *apiConn, ops []Op) ([]OpResult, error) {
	results := make([]OpResult, 0, len(ops))
	for i, op := range ops {
		res := OpResult{Index: i, Menu: op.Menu, Action: op.Action, OK: true}
		_ = api.conn.SetDeadline(time.Now().Add(perOpTimeout))
		res.OK, res.Error, res.Note = execOp(api, op)
		if !res.OK && op.Optional {
			// on-error={} convergence: hardware-dependent ops must not stop
			// the batch — the trap is preserved as a note.
			res.Note = "optional op failed: " + res.Error
			res.OK = true
			res.Error = ""
		}
		results = append(results, res)
		if !res.OK {
			break // stop on first failure
		}
	}
	return results, nil
}

func execOp(api *apiConn, op Op) (ok bool, errMsg string, note string) {
	switch op.Action {
	case OpDisconnectSession:
		user := op.Params["user"]
		if user == "" {
			return false, "disconnect_session requires params.user", ""
		}
		replies, err := api.talk([]string{"/ip/hotspot/active/print", "?user=" + user})
		if err != nil {
			return false, err.Error(), ""
		}
		ids := allRowIDs(replies)
		if len(ids) == 0 {
			return true, "", "no active session for user; skipped"
		}
		words := []string{"/ip/hotspot/active/remove"}
		for _, id := range ids {
			words = append(words, "=.id="+id)
		}
		if err := expectDone(api, words); err != nil {
			return false, err.Error(), ""
		}
		return true, "", fmt.Sprintf("removed %d session(s)", len(ids))
	case OpDisableFactoryAdmin:
		// RB-08: find the factory admin, disable it. Missing account → skip
		// (already renamed/deleted by the operator) like on-error={} in RSC.
		// API protocol queries are ?key=value; "=name=admin" is an OUTPUT
		// attribute (device-verified 2026-10-04: it matched nothing and the
		// disable silently skipped as OK).
		replies, err := api.talk([]string{"/user/print", "?name=admin"})
		if err != nil {
			return false, err.Error(), ""
		}
		id := findRowID(replies)
		if id == "" {
			return true, "", "factory admin not found; skipped"
		}
		if err := expectDone(api, []string{"/user/set", "=.id=" + id, "=disabled=yes"}); err != nil {
			return false, err.Error(), ""
		}
		return true, "", ""
	case OpReboot:
		if err := expectDone(api, []string{"/system/reboot"}); err != nil {
			return false, err.Error(), ""
		}
		return true, "", ""
	case OpRemoveWhere:
		// Device-verified (L009UiGS, ROS 7.24.4, 2026-10-04): /remove rejects
		// same-sentence ?queries with "missing =.id=" — resolve ids via print,
		// then remove them explicitly (remove-by-.id is canonical).
		replies, err := api.talk(append([]string{op.Menu + "/print"}, queryWords(op.Match)...))
		if err != nil {
			return false, err.Error(), ""
		}
		// A print trap (unknown menu, bad query) must surface as a failure —
		// swallowing it would read as "nothing matched, OK".
		for _, sent := range replies {
			if len(sent) > 0 && sent[0] == "!trap" {
				msg := "routeros trap"
				for _, w := range sent[1:] {
					if strings.HasPrefix(w, "=message=") {
						msg = strings.TrimPrefix(w, "=message=")
					}
				}
				return false, msg, ""
			}
		}
		ids := allRowIDs(replies)
		if len(ids) == 0 {
			return true, "", "no matching entries; skipped"
		}
		words := []string{op.Menu + "/remove"}
		for _, id := range ids {
			words = append(words, "=.id="+id)
		}
		if err := expectDone(api, words); err != nil {
			return false, err.Error(), ""
		}
		return true, "", fmt.Sprintf("removed %d", len(ids))
	case OpAdd:
		words := append([]string{op.Menu + "/add"}, paramWords(op.Params)...)
		if err := expectDone(api, words); err != nil {
			return false, err.Error(), ""
		}
		return true, "", ""
	case OpSet:
		params := paramWords(op.Params)
		if len(op.Match) == 0 {
			// Global set (menus like /system/identity, /system/ntp/client).
			words := append([]string{op.Menu + "/set"}, params...)
			if err := expectDone(api, words); err != nil {
				return false, err.Error(), ""
			}
			return true, "", ""
		}
		// ROS 7 set needs .id: find-by-match then set.
		printWords := append([]string{op.Menu + "/print"}, queryWords(op.Match)...)
		replies, err := api.talk(printWords)
		if err != nil {
			return false, err.Error(), ""
		}
		id := findRowID(replies)
		if id == "" {
			// Nothing matched — converge silently like on-error={} in RSC.
			return true, "", "no matching entry; skipped"
		}
		words := append([]string{op.Menu + "/set", "=.id=" + id}, params...)
		if err := expectDone(api, words); err != nil {
			return false, err.Error(), ""
		}
		return true, "", ""
	default:
		return false, "unsupported action " + op.Action, ""
	}
}

// allRowIDs extracts every .id from the !re sentences of a print reply.
func allRowIDs(replies [][]string) []string {
	ids := make([]string, 0, 4)
	for _, sent := range replies {
		if len(sent) == 0 || sent[0] != "!re" {
			continue
		}
		for _, w := range sent[1:] {
			if strings.HasPrefix(w, "=.id=") {
				ids = append(ids, strings.TrimPrefix(w, "=.id="))
				break
			}
		}
	}
	return ids
}

// findRowID extracts .id from the first !re sentence of a print reply.
func findRowID(replies [][]string) string {
	for _, sent := range replies {
		if len(sent) == 0 || sent[0] != "!re" {
			continue
		}
		for _, w := range sent[1:] {
			if strings.HasPrefix(w, "=.id=") {
				return strings.TrimPrefix(w, "=.id=")
			}
		}
	}
	return ""
}

// expectDone sends one sentence and maps !trap/!fatal to an error.
func expectDone(api *apiConn, words []string) error {
	replies, err := api.talk(words)
	if err != nil {
		return err
	}
	for _, sent := range replies {
		if len(sent) == 0 {
			continue
		}
		switch sent[0] {
		case "!trap", "!fatal":
			msg := "routeros trap"
			for _, w := range sent[1:] {
				if strings.HasPrefix(w, "=message=") {
					msg = strings.TrimPrefix(w, "=message=")
				}
			}
			return fmt.Errorf("%s (%s)", msg, words[0])
		}
	}
	return nil
}

// queryWords builds sorted query words for deterministic sentences.
// Empty values must use "?key=" (equality with empty string) — a bare "?key"
// is an existence test in the RouterOS API and would over-match.
func queryWords(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		out = append(out, "?"+k+"="+m[k])
	}
	return out
}

// paramWords builds sorted "=k=v" parameter words.
func paramWords(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		out = append(out, "="+k+"="+m[k])
	}
	return out
}
