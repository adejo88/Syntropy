package ros

import (
	"fmt"
	"net"
	"net/url"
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
	// removes the hotspot active session for Params["user"], optionally narrowed
	// by Params["session_id"] — used when RADIUS CoA Disconnect gets no ACK
	// (device-verified 2026-10-05: RouterOS 7.24
	// silently drops CoA for sessions whose acct-session-id it does not
	// recognize). Mirrors fleet.OpActionDisconnectSession.
	OpDisconnectSession = "disconnect_session"
	// OpEnsureCoASource is the only way to touch /radius. It registers the hub
	// tunnel address so RouterOS will answer CoA from that source, without
	// opening the menu to arbitrary adds that could retarget hotspot auth.
	OpEnsureCoASource = "ensure_coa_source"
	// OpProbeCapabilities is read-only: edge policy, ROS/board, API service, uptime.
	OpProbeCapabilities = "probe_capabilities"
	// OpRepairEdgePolicy is a privileged action used only with the named full
	// management credential. It repairs the canonical syntropy-edge policy.
	OpRepairEdgePolicy = "repair_edge_policy"
	// OpEnsureHotspotHTML downloads the versioned captive HTML bundle from the API.
	OpEnsureHotspotHTML = "ensure_hotspot_html"
	// OpVerifyHotspotReady is read-only configuration evidence before ready.
	OpVerifyHotspotReady = "verify_hotspot_ready"
	// OpInspectHotspot is read-only operational evidence for support.
	OpInspectHotspot = "inspect_hotspot"
	// OpEnsureNamedAdmin creates or updates the synops-<id> full admin.
	// It is the only /user write besides disabling the factory admin.
	OpEnsureNamedAdmin = "ensure_named_admin"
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
	"/ip/hotspot/user-profile":              {}, // legacy name; API needs user/profile
	"/ip/hotspot/user/profile":              {},
	"/ip/hotspot/walled-garden":             {},
	"/ip/hotspot/walled-garden/ip":          {},
	"/ip/hotspot/ip-binding":                {},
	"/ip/firewall/filter":                   {},
	"/ip/firewall/nat":                      {},
	"/ip/firewall/address-list":             {},
	"/ip/firewall/mangle":                   {},
	"/ip/dns":                               {},
	"/ip/dns/static":                        {},
	"/interface/bridge":                     {},
	"/interface/bridge/port":                {},
	"/interface/bridge/vlan":                {},
	"/interface/vlan":                       {},
	"/ip/dhcp-server/lease":                 {},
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
	// Configuration plan menus (Timezone/NTP and the static or PPPoE WAN
	// steps). Without them every apply stopped at its second step with
	// "menu forbidden".
	"/system/clock":              {},
	"/system/ntp/client/servers": {},
	"/ip/dhcp-client":            {},
	"/ip/route":                  {},
	"/interface/pppoe-client":    {},
}

// radiusOwnedComments are the only /radius rows a plain add/remove_where may
// touch: the hotspot client and the CoA source the Configuration plan owns.
// Any other /radius op still needs a guarded action (ensure_coa_source).
var radiusOwnedComments = map[string]struct{}{
	"syntropy-radius":     {},
	"syntropy-coa-source": {},
}

func radiusOpOwned(op Op) bool {
	switch op.Action {
	case OpRemoveWhere:
		if len(op.Match) != 1 {
			return false
		}
		_, ok := radiusOwnedComments[op.Match["comment"]]
		return ok
	case OpAdd:
		_, ok := radiusOwnedComments[op.Params["comment"]]
		return ok
	}
	return false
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
			if op.Menu != "/ip/hotspot/active" || op.Params["user"] == "" || len(op.Params) > 2 {
				return fmt.Errorf("op %d: disconnect_session requires params.user and optional params.session_id", i)
			}
			if len(op.Params) == 2 && op.Params["session_id"] == "" {
				return fmt.Errorf("op %d: disconnect_session session_id must not be empty", i)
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
		if op.Action == OpEnsureNamedAdmin {
			if op.Menu != "/user" || len(op.Match) != 0 || len(op.Params) != 2 || !namedAdminUser(op.Params["name"]) || op.Params["password"] == "" {
				return fmt.Errorf("op %d: ensure_named_admin requires a synops- name and password", i)
			}
			if strings.ContainsAny(op.Params["password"], "\"\n") {
				return fmt.Errorf("op %d: ensure_named_admin password is not usable", i)
			}
			continue
		}
		if op.Action == OpEnsureCoASource {
			// The ONLY way to touch /radius. address + secret, nothing else.
			if op.Menu != "/radius" || len(op.Match) != 0 || len(op.Params) != 2 || op.Params["address"] == "" || op.Params["secret"] == "" {
				return fmt.Errorf("op %d: ensure_coa_source requires address and secret", i)
			}
			continue
		}
		if op.Action == OpProbeCapabilities {
			if op.Menu != "/system/resource" || len(op.Match) != 0 || len(op.Params) != 0 {
				return fmt.Errorf("op %d: probe_capabilities takes no match/params", i)
			}
			continue
		}
		if op.Action == OpRepairEdgePolicy {
			if op.Menu != "/user/group" || len(op.Match) != 0 || len(op.Params) != 0 {
				return fmt.Errorf("op %d: repair_edge_policy takes no match/params", i)
			}
			continue
		}
		if op.Action == OpEnsureHotspotHTML {
			if op.Menu != "/ip/hotspot" || len(op.Match) != 0 || len(op.Params) != 2 || op.Params["base_url"] == "" || op.Params["slug"] == "" {
				return fmt.Errorf("op %d: ensure_hotspot_html requires base_url and slug", i)
			}
			continue
		}
		if op.Action == OpVerifyHotspotReady {
			if op.Menu != "/ip/hotspot" || len(op.Match) != 0 || len(op.Params) != 2 || op.Params["slug"] == "" || op.Params["dns_name"] == "" {
				return fmt.Errorf("op %d: verify_hotspot_ready requires slug and dns_name", i)
			}
			continue
		}
		if op.Action == OpInspectHotspot {
			if op.Menu != "/ip/hotspot" || len(op.Match) != 0 || len(op.Params) != 0 {
				return fmt.Errorf("op %d: inspect_hotspot takes no match/params", i)
			}
			continue
		}
		if op.Menu == "/radius" {
			if !radiusOpOwned(op) {
				return fmt.Errorf("op %d: menu %q forbidden outside syntropy-owned rows", i, op.Menu)
			}
		} else if _, ok := allowedMenus[op.Menu]; !ok {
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
	api.reopen = func() error {
		next, err := net.DialTimeout("tcp", c.Addr, timeout)
		if err != nil {
			return err
		}
		_ = api.conn.Close()
		api.conn = next
		return api.login(user, c.Pass)
	}
	if err := api.login(user, c.Pass); err != nil {
		return nil, err
	}
	return runOpsConn(api, ops)
}

// maxReconnects bounds how often one batch may redial after the API session
// drops (tunnel blip, router busy). Each redial re-runs only the failed op.
const maxReconnects = 3

// opDeadline is the per-op read/write deadline in a batch. A var for tests.
var opDeadline = perOpTimeout

// reconnectBackoff is the pause before redial n (1-based). A var for tests.
var reconnectBackoff = func(n int) time.Duration { return time.Duration(n) * 2 * time.Second }

// connLost reports an op error that came from the API session itself, not
// from a RouterOS trap.
func connLost(msg string) bool {
	m := strings.ToLower(msg)
	for _, k := range []string{"i/o timeout", "eof", "connection reset", "broken pipe", "use of closed network connection", "closed pipe"} {
		if strings.Contains(m, k) {
			return true
		}
	}
	return false
}

// addAlreadyApplied checks, after a reconnect, whether an add whose reply was
// lost did land: a row with every param equal already exists. Re-adding
// would duplicate it.
func addAlreadyApplied(api *apiConn, op Op) bool {
	if op.Action != OpAdd || len(op.Params) == 0 {
		return false
	}
	words := []string{op.Menu + "/print", "=.proplist=.id"}
	keys := make([]string, 0, len(op.Params))
	for k := range op.Params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		words = append(words, "?"+k+"="+op.Params[k])
	}
	replies, err := api.talk(words)
	if err != nil || replyTrap(replies) != "" {
		return false
	}
	return len(allRowIDs(replies)) > 0
}

func runOpsConn(api *apiConn, ops []Op) ([]OpResult, error) {
	results := make([]OpResult, 0, len(ops))
	reconnects := 0
	for i, op := range ops {
		res := OpResult{Index: i, Menu: op.Menu, Action: op.Action, OK: true}
		_ = api.conn.SetDeadline(time.Now().Add(opDeadline))
		if op.Action == OpAdd && addAlreadyApplied(api, op) {
			res.Note = "already exists; skipped"
		} else {
			res.OK, res.Error, res.Note = execOp(api, op)
		}
		// Resume after a dropped session: redial, log in again, and retry
		// only this op. Every op is idempotent (remove_where/set converge;
		// an add is checked for a landed copy first).
		for !res.OK && connLost(res.Error) && api.reopen != nil && reconnects < maxReconnects {
			reconnects++
			time.Sleep(reconnectBackoff(reconnects))
			if err := api.reopen(); err != nil {
				res.Error = fmt.Sprintf("%s; reconnect %d failed: %v", res.Error, reconnects, err)
				continue
			}
			_ = api.conn.SetDeadline(time.Now().Add(opDeadline))
			if addAlreadyApplied(api, op) {
				res.OK, res.Error, res.Note = true, "", fmt.Sprintf("applied before reconnect %d; not re-added", reconnects)
				break
			}
			_ = api.conn.SetDeadline(time.Now().Add(opDeadline))
			prev := res.Error
			res.OK, res.Error, res.Note = execOp(api, op)
			if res.OK {
				res.Note = strings.TrimSpace(fmt.Sprintf("retried after reconnect %d (%s) %s", reconnects, prev, res.Note))
			}
		}
		if !res.OK && op.Optional && !connLost(res.Error) {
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

// edgeGroupPolicy is the whole syntropy-edge policy list. RouterOS replaces
// the property on set, so a shorter list would drop read, write, and api.
// ftp is the file policy /tool/fetch and /file need to install hotspot HTML.
// It does not enable the FTP service; Configure leaves that service disabled.
const edgeGroupPolicy = "read,write,api,test,reboot,password,sensitive,policy,ftp,!local,!telnet,!ssh,!web"

func placeCoAInputFirst(api *apiConn, addr string) (string, error) {
	existing, err := api.talk([]string{"/ip/firewall/filter/print", "?comment=syntropy-coa-in"})
	if err != nil {
		return "", err
	}
	if trap := replyTrap(existing); trap != "" {
		return "", fmt.Errorf("%s", trap)
	}
	if ids := allRowIDs(existing); len(ids) > 0 {
		words := []string{"/ip/firewall/filter/remove"}
		for _, id := range ids {
			words = append(words, "=.id="+id)
		}
		if err := expectDone(api, words); err != nil {
			return "", err
		}
	}
	if err := expectDone(api, []string{
		"/ip/firewall/filter/add",
		"=chain=input",
		"=action=accept",
		"=protocol=udp",
		// 3799 is the port this fleet pins. 1700 is the RouterOS default for
		// /radius incoming. Accept both so a listener that stayed on 1700 is
		// not dropped before RADIUS can NAK.
		"=dst-port=1700,3799",
		"=in-interface=wg-syntropy",
		"=src-address=" + addr,
		"=comment=syntropy-coa-in",
	}); err != nil {
		return "", err
	}
	added, err := api.talk([]string{"/ip/firewall/filter/print", "?comment=syntropy-coa-in"})
	if err != nil {
		return "", err
	}
	if trap := replyTrap(added); trap != "" {
		return "", fmt.Errorf("%s", trap)
	}
	id := findRowID(added)
	if id == "" {
		return "", fmt.Errorf("syntropy-coa-in was not created")
	}
	rules, err := api.talk([]string{"/ip/firewall/filter/print", "=.proplist=.id,chain,comment,dynamic"})
	if err != nil {
		return "", err
	}
	if trap := replyTrap(rules); trap != "" {
		return "", fmt.Errorf("%s", trap)
	}
	anchor, anchorComment := firstInputRule(rules, id)
	summary := inputRuleSummary(rules)
	if anchor == "" {
		// A proplist print that omits chain would hide every anchor. Read the
		// full rows once before giving up and leaving the accept at the bottom.
		full, err := api.talk([]string{"/ip/firewall/filter/print"})
		if err != nil {
			return "", err
		}
		if trap := replyTrap(full); trap != "" {
			return "", fmt.Errorf("%s", trap)
		}
		rules = full
		anchor, anchorComment = firstInputRule(rules, id)
		summary = inputRuleSummary(rules)
	}
	if anchor == "" {
		return "coa accept added; no earlier input rule (" + summary + ")", nil
	}
	// place-before on add is ignored by some RouterOS 7 builds, which leaves
	// the accept after a terminal drop. move's destination is the rule it
	// must sit above.
	if err := expectDone(api, []string{"/ip/firewall/filter/move", "=numbers=" + id, "=destination=" + anchor}); err != nil {
		anchor, anchorComment = firstStaticInputRule(rules, id)
		if anchor == "" {
			return "", err
		}
		if err2 := expectDone(api, []string{"/ip/firewall/filter/move", "=numbers=" + id, "=destination=" + anchor}); err2 != nil {
			return "", err2
		}
	}
	if anchorComment == "" {
		anchorComment = anchor
	}
	return "coa accept before " + anchorComment + " (" + summary + ")", nil
}

func firstInputRule(replies [][]string, self string) (id, comment string) {
	for _, sent := range replies {
		if len(sent) == 0 || sent[0] != "!re" {
			continue
		}
		rid := sentenceAttr(sent, ".id")
		if rid == "" || rid == self || sentenceAttr(sent, "chain") != "input" {
			continue
		}
		return rid, sentenceAttr(sent, "comment")
	}
	return "", ""
}

func firstStaticInputRule(replies [][]string, self string) (id, comment string) {
	for _, sent := range replies {
		if len(sent) == 0 || sent[0] != "!re" {
			continue
		}
		rid := sentenceAttr(sent, ".id")
		if rid == "" || rid == self || sentenceAttr(sent, "chain") != "input" {
			continue
		}
		if sentenceAttr(sent, "dynamic") == "true" {
			continue
		}
		return rid, sentenceAttr(sent, "comment")
	}
	return "", ""
}

// coaObserve reads the listener, the RADIUS clients, and the CoA accept rule
// without .proplist. A proplist print on these menus returned empty fields
// while talk() swallowed the trap. Attribute names that contain "secret" are
// dropped before the note is built. The caller also redacts the secret value.
func coaObserve(api *apiConn) string {
	in := observeRows(api, []string{"/radius/incoming/print"}, []string{"accept", "port"}, 1)
	rad := observeRows(api, []string{"/radius/print"}, []string{"address", "service", "comment", "disabled"}, 4)
	fw := observeRows(api, []string{"/ip/firewall/filter/print", "?comment=syntropy-coa-in"}, []string{"src-address", "in-interface", "dst-port"}, 2)
	return "incoming=" + in + " radius=" + rad + " rule=" + fw
}

func observeRows(api *apiConn, words, want []string, max int) string {
	replies, err := api.talk(words)
	if err != nil {
		return "unread"
	}
	if trap := replyTrap(replies); trap != "" {
		return "trap:" + oneLine(trap)
	}
	var rows []string
	for _, sent := range replies {
		if len(sent) == 0 || sent[0] != "!re" || len(rows) >= max {
			continue
		}
		parts := make([]string, 0, len(want)+1)
		for _, key := range want {
			if strings.Contains(strings.ToLower(key), "secret") {
				continue
			}
			parts = append(parts, sentenceAttr(sent, key))
		}
		parts = append(parts, "attrs="+strings.Join(attrNames(sent), "|"))
		rows = append(rows, strings.Join(parts, "/"))
	}
	if len(rows) == 0 {
		return "none"
	}
	return strings.Join(rows, ",")
}

func attrNames(sent []string) []string {
	names := make([]string, 0, 8)
	for _, w := range sent[1:] {
		if len(names) >= 12 || !strings.HasPrefix(w, "=") {
			continue
		}
		key, _, ok := strings.Cut(w[1:], "=")
		if !ok || key == "" || strings.Contains(strings.ToLower(key), "secret") {
			continue
		}
		names = append(names, key)
	}
	return names
}

func oneLine(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	if len(s) > 80 {
		return s[:80]
	}
	return s
}

func inputRuleSummary(replies [][]string) string {
	rows := 0
	var input []string
	for _, sent := range replies {
		if len(sent) == 0 || sent[0] != "!re" {
			continue
		}
		rows++
		if sentenceAttr(sent, "chain") != "input" || len(input) >= 6 {
			continue
		}
		label := sentenceAttr(sent, "comment")
		if label == "" {
			label = sentenceAttr(sent, ".id")
		}
		input = append(input, label)
	}
	return fmt.Sprintf("rows=%d input=%s", rows, strings.Join(input, ","))
}

func ensureEdgeSecretPolicy(api *apiConn) (string, error) {
	replies, err := api.talk([]string{"/user/group/print", "?name=syntropy-edge"})
	if err != nil {
		return "group=unread", err
	}
	if trap := replyTrap(replies); trap != "" {
		return "group=trap:" + oneLine(trap), fmt.Errorf("%s", trap)
	}
	id := findRowID(replies)
	if id == "" {
		return "group=missing", nil
	}
	current := ""
	for _, sent := range replies {
		if len(sent) > 0 && sent[0] == "!re" {
			current = sentenceAttr(sent, "policy")
			break
		}
	}
	flags := policyFlags(current)
	if fullEdgePolicySatisfied(current) {
		return "group=" + flags, nil
	}
	// Setting a group policy requires the policy bit. syntropy-edge is created
	// without it, so this often traps. The caller still reports the flags.
	if err := expectDone(api, []string{"/user/group/set", "=.id=" + id, "=policy=" + edgeGroupPolicy}); err != nil {
		return "group=" + flags + " group-set=" + oneLine(err.Error()), err
	}
	return "group=" + flags + " group-set=ok", nil
}

func policyFlags(list string) string {
	var have []string
	// Order is the preflight contract: the API looks for
	// group=read|write|api|test|reboot|password|sensitive|policy.
	for _, name := range []string{"read", "write", "api", "test", "reboot", "password", "sensitive", "policy", "ftp"} {
		if policyGrants(list, name) {
			have = append(have, name)
		}
	}
	if len(have) == 0 {
		return "none"
	}
	return strings.Join(have, "|")
}

// userRoles reports the factory admin, the named management user, and the
// edge user by their comments. It does not copy account names.
func userRoles(api *apiConn) string {
	replies, err := api.talk([]string{"/user/print"})
	if err != nil {
		return "users=unread"
	}
	if trap := replyTrap(replies); trap != "" {
		return "users=trap:" + oneLine(trap)
	}
	var parts []string
	for _, sent := range replies {
		if len(sent) == 0 || sent[0] != "!re" {
			continue
		}
		label := ""
		switch sentenceAttr(sent, "comment") {
		case "syntropy-admin":
			label = "named-admin"
		case "syntropy-metrics":
			label = "edge"
		default:
			if sentenceAttr(sent, "name") == "admin" {
				label = "factory-admin"
			}
		}
		if label == "" {
			continue
		}
		parts = append(parts, label+"="+sentenceAttr(sent, "group")+"/"+sentenceAttr(sent, "disabled"))
	}
	if len(parts) == 0 {
		return "users=none"
	}
	return "users=" + strings.Join(parts, ",")
}

func policyGrants(list, name string) bool {
	for _, item := range strings.Split(list, ",") {
		if strings.TrimSpace(item) == name {
			return true
		}
	}
	return false
}

func fullEdgePolicySatisfied(current string) bool {
	for _, name := range []string{"read", "write", "api", "test", "reboot", "password", "sensitive", "policy", "ftp"} {
		if !policyGrants(current, name) {
			return false
		}
	}
	return true
}

func probeEdgeCapabilities(api *apiConn) (string, error) {
	group := "group=unread"
	replies, err := api.talk([]string{"/user/group/print", "?name=syntropy-edge"})
	if err != nil {
		return group, err
	}
	if trap := replyTrap(replies); trap != "" {
		return group + "=trap:" + oneLine(trap), fmt.Errorf("%s", trap)
	}
	current := ""
	for _, sent := range replies {
		if len(sent) > 0 && sent[0] == "!re" {
			current = sentenceAttr(sent, "policy")
			break
		}
	}
	group = "group=" + policyFlags(current)
	resource, err := api.talk([]string{"/system/resource/print"})
	if err != nil {
		return group, err
	}
	version, board, uptime := "", "", ""
	for _, sent := range resource {
		if len(sent) == 0 || sent[0] != "!re" {
			continue
		}
		version = sentenceAttr(sent, "version")
		board = sentenceAttr(sent, "board-name")
		uptime = sentenceAttr(sent, "uptime")
	}
	service, err := api.talk([]string{"/ip/service/print", "?name=api"})
	if err != nil {
		return group, err
	}
	disabled, available := "", ""
	for _, sent := range service {
		if len(sent) == 0 || sent[0] != "!re" {
			continue
		}
		disabled = sentenceAttr(sent, "disabled")
		available = sentenceAttr(sent, "available-from")
		if available == "" {
			available = sentenceAttr(sent, "address")
		}
	}
	return group + "; api_disabled=" + disabled + "; api_available=" + available + "; uptime=" + uptime + "; ros=" + version + "; board=" + board, nil
}

func repairEdgePolicy(api *apiConn) (string, error) {
	replies, err := api.talk([]string{"/user/group/print", "?name=syntropy-edge"})
	if err != nil {
		return "", err
	}
	if trap := replyTrap(replies); trap != "" {
		return "", fmt.Errorf("%s", trap)
	}
	id := findRowID(replies)
	if id == "" {
		return "", fmt.Errorf("syntropy-edge group is missing")
	}
	current := ""
	for _, sent := range replies {
		if len(sent) > 0 && sent[0] == "!re" {
			current = sentenceAttr(sent, "policy")
			break
		}
	}
	if fullEdgePolicySatisfied(current) && policyGrants(current, "ftp") {
		return "group=" + policyFlags(current) + " already_canonical", nil
	}
	if err := expectDone(api, []string{"/user/group/set", "=.id=" + id, "=policy=" + edgeGroupPolicy}); err != nil {
		return "", err
	}
	verify, err := api.talk([]string{"/user/group/print", "?name=syntropy-edge"})
	if err != nil {
		return "", err
	}
	for _, sent := range verify {
		if len(sent) > 0 && sent[0] == "!re" && fullEdgePolicySatisfied(sentenceAttr(sent, "policy")) {
			// RouterOS applies group-policy changes only to new sessions.
			if api.reopen != nil {
				if err := api.reopen(); err != nil {
					return "", fmt.Errorf("edge policy repaired but re-login failed: %w", err)
				}
			}
			return "group=" + policyFlags(sentenceAttr(sent, "policy")) + " repaired", nil
		}
	}
	return "", fmt.Errorf("edge policy verification failed after repair")
}

var hotspotHTMLFiles = []string{"login.html", "redirect.html", "rlogin.html", "connect.html", "alogin.html", "error.html"}

const hotspotHTMLDirectory = "hotspot-syntropy"

func ensureHotspotHTMLDirectory(api *apiConn) error {
	rows, err := api.talk([]string{"/file/print", "?name=" + hotspotHTMLDirectory})
	if err != nil {
		return err
	}
	if len(allRowIDs(rows)) > 0 {
		return nil
	}
	if err := expectDone(api, []string{"/file/add", "=type=directory", "=name=" + hotspotHTMLDirectory}); err != nil {
		return fmt.Errorf("create %s directory failed: %w", hotspotHTMLDirectory, err)
	}
	return nil
}

// ensureEdgeFilePolicy grants the ftp policy bit when this login is allowed
// to rewrite the group. syntropy-edge created by an older Connect command
// has !ftp, and /tool/fetch then returns "cannot open file: permission denied".
// A login that does not itself hold ftp cannot grant it; Connect removes and
// recreates the group as the pasting admin, which can.
func ensureEdgeFilePolicy(api *apiConn) error {
	replies, err := api.talk([]string{"/user/group/print", "?name=syntropy-edge"})
	if err != nil {
		return err
	}
	if trap := replyTrap(replies); trap != "" {
		return fmt.Errorf("%s", trap)
	}
	id := findRowID(replies)
	if id == "" {
		return fmt.Errorf("syntropy-edge group is missing")
	}
	current := ""
	for _, sent := range replies {
		if len(sent) > 0 && sent[0] == "!re" {
			current = sentenceAttr(sent, "policy")
			break
		}
	}
	if policyGrants(current, "ftp") {
		return nil
	}
	if err := expectDone(api, []string{"/user/group/set", "=.id=" + id, "=policy=" + edgeGroupPolicy}); err != nil {
		return fmt.Errorf("hotspot files need the ftp policy on group syntropy-edge, and this login cannot grant it (%s). Paste the Connect command again, then run Configure", oneLine(err.Error()))
	}
	return nil
}

func removeFileByName(api *apiConn, name string) error {
	rows, err := api.talk([]string{"/file/print", "?name=" + name})
	if err != nil {
		return err
	}
	ids := allRowIDs(rows)
	for _, id := range ids {
		if err := expectDone(api, []string{"/file/remove", "=.id=" + id}); err != nil {
			return err
		}
	}
	return nil
}

func hotspotFileContents(api *apiConn, name string) (string, error) {
	if name == "" {
		return "", fmt.Errorf("hotspot file name is empty")
	}
	contents, err := api.talk([]string{"/file/print", "?name=" + name, "=.proplist=contents"})
	if err != nil {
		return "", err
	}
	if trap := replyTrap(contents); trap != "" {
		return "", fmt.Errorf("read hotspot file contents failed: %s", trap)
	}
	body := ""
	for _, sent := range contents {
		body += sentenceAttr(sent, "contents")
	}
	if body == "" {
		return "", fmt.Errorf("hotspot file contents are empty")
	}
	return body, nil
}

func ensureHotspotHTML(api *apiConn, op Op) (string, error) {
	base := strings.TrimRight(strings.TrimSpace(op.Params["base_url"]), "/")
	slug := strings.Trim(strings.TrimSpace(op.Params["slug"]), "/")
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "https" && u.Scheme != "http") {
		return "", fmt.Errorf("invalid hotspot HTML base_url")
	}
	for _, ch := range slug {
		if (ch < 'a' || ch > 'z') && (ch < '0' || ch > '9') && ch != '-' {
			return "", fmt.Errorf("invalid hotspot portal slug")
		}
	}
	if slug == "" {
		return "", fmt.Errorf("hotspot portal slug required")
	}
	if err := ensureEdgeFilePolicy(api); err != nil {
		return "", err
	}
	if err := ensureHotspotHTMLDirectory(api); err != nil {
		return "", err
	}
	for _, file := range hotspotHTMLFiles {
		name := hotspotHTMLDirectory + "/" + file
		previous := name + ".syntropy-prev"
		_ = removeFileByName(api, previous)
		_, _ = api.talk([]string{"/file/copy", "=source=" + name, "=destination=" + previous})
		_ = removeFileByName(api, name)
		_ = api.conn.SetDeadline(time.Now().Add(30 * time.Second))
		fetch := []string{
			"/tool/fetch",
			"=url=" + base + "/hotspot/" + slug + "/" + file,
			"=mode=" + u.Scheme,
			"=dst-path=" + name,
			"=duration=15s",
		}
		if err := expectDone(api, fetch); err != nil {
			return "", fmt.Errorf("download %s failed: %w", file, err)
		}
		rows, err := api.talk([]string{"/file/print", "?name=" + name})
		if err != nil {
			return "", err
		}
		if trap := replyTrap(rows); trap != "" {
			return "", fmt.Errorf("verify %s failed: %s", file, trap)
		}
		if len(allRowIDs(rows)) == 0 {
			return "", fmt.Errorf("download %s produced no file", file)
		}
		if file == "login.html" {
			body, err := hotspotFileContents(api, name)
			if err != nil {
				return "", err
			}
			if !strings.Contains(body, "/p/"+slug) {
				return "", fmt.Errorf("hotspot login.html does not reference /p/%s", slug)
			}
		}
	}
	profiles, err := api.talk([]string{"/ip/hotspot/profile/print", "?name=syntropy-profile"})
	if err != nil {
		return "", err
	}
	profileID := findRowID(profiles)
	if profileID == "" {
		return "", fmt.Errorf("hotspot profile syntropy-profile is missing after HTML install")
	}
	if err := expectDone(api, []string{"/ip/hotspot/profile/set", "=.id=" + profileID, "=html-directory=hotspot", "=html-directory-override=" + hotspotHTMLDirectory}); err != nil {
		return "", fmt.Errorf("point hotspot profile at %s failed: %w", hotspotHTMLDirectory, err)
	}
	return "hotspot HTML bundle installed in " + hotspotHTMLDirectory + " for /p/" + slug, nil
}

func requireROSRow(api *apiConn, words []string, label string) error {
	rows, err := api.talk(words)
	if err != nil {
		return err
	}
	if trap := replyTrap(rows); trap != "" {
		return fmt.Errorf("%s: %s", label, trap)
	}
	if len(allRowIDs(rows)) == 0 {
		return fmt.Errorf("%s is missing", label)
	}
	return nil
}

func verifyHotspotReady(api *apiConn, op Op) (string, error) {
	slug := strings.Trim(strings.TrimSpace(op.Params["slug"]), "/")
	dnsName := strings.TrimSpace(op.Params["dns_name"])
	checks := []struct {
		words []string
		label string
	}{
		{[]string{"/ip/hotspot/profile/print", "?name=syntropy-profile"}, "hotspot profile"},
		{[]string{"/ip/hotspot/print", "?name=hs-syntropy"}, "hotspot server"},
		{[]string{"/ip/hotspot/user/profile/print", "?name=syntropy-1dev"}, "device tier profile"},
		{[]string{"/ip/dhcp-server/network/print", "?comment=syntropy-hs"}, "hotspot DHCP network"},
		{[]string{"/radius/print", "?comment=syntropy-radius"}, "RADIUS client"},
		{[]string{"/ip/dns/static/print", "?name=" + dnsName}, "hotspot DNS static entry"},
		{[]string{"/ip/hotspot/walled-garden/print", "?comment=syntropy-portal"}, "portal walled-garden"},
		{[]string{"/file/print", "?name=" + hotspotHTMLDirectory + "/login.html"}, "hotspot login.html"},
		{[]string{"/file/print", "?name=" + hotspotHTMLDirectory + "/redirect.html"}, "hotspot redirect.html"},
		{[]string{"/file/print", "?name=" + hotspotHTMLDirectory + "/rlogin.html"}, "hotspot rlogin.html"},
	}
	for _, check := range checks {
		if err := requireROSRow(api, check.words, check.label); err != nil {
			return "", err
		}
	}
	servers, err := api.talk([]string{"/ip/hotspot/print", "?name=hs-syntropy", "=.proplist=disabled"})
	if err != nil {
		return "", err
	}
	for _, sent := range servers {
		if len(sent) > 0 && sent[0] == "!re" && sentenceAttr(sent, "disabled") == "yes" {
			return "", fmt.Errorf("hotspot server hs-syntropy is disabled")
		}
	}
	profiles, err := api.talk([]string{"/ip/hotspot/profile/print", "?name=syntropy-profile"})
	if err != nil {
		return "", err
	}
	for _, sent := range profiles {
		if len(sent) > 0 && sent[0] == "!re" {
			if sentenceAttr(sent, "html-directory") != "hotspot" || sentenceAttr(sent, "html-directory-override") != hotspotHTMLDirectory {
				return "", fmt.Errorf("hotspot profile is not using %s", hotspotHTMLDirectory)
			}
		}
	}
	_, err = api.talk([]string{"/file/print", "?name=" + hotspotHTMLDirectory + "/login.html"})
	if err != nil {
		return "", err
	}
	body, err := hotspotFileContents(api, hotspotHTMLDirectory+"/login.html")
	if err != nil {
		return "", err
	}
	if !strings.Contains(body, "/p/"+slug) {
		return "", fmt.Errorf("hotspot login.html does not reference /p/%s", slug)
	}
	incoming, err := api.talk([]string{"/radius/incoming/print", "=.proplist=accept,port"})
	if err != nil {
		return "", err
	}
	accept, port := "", ""
	for _, sent := range incoming {
		accept = sentenceAttr(sent, "accept")
		port = sentenceAttr(sent, "port")
	}
	incomingNote := ""
	if accept == "" && port == "" {
		// Some RouterOS 7.25 builds return no attributes for this singleton even
		// when it exists. Converge it explicitly and record that the readback was
		// unavailable; the apply still requires a real guest test before ready.
		if err := expectDone(api, []string{"/radius/incoming/set", "=accept=yes", "=port=3799"}); err != nil {
			return "", fmt.Errorf("enable RADIUS incoming on UDP 3799 failed: %w", err)
		}
		incomingNote = "; incoming=set-with-empty-readback"
	} else if accept != "yes" || port != "3799" {
		return "", fmt.Errorf("RADIUS incoming is not enabled on UDP 3799 (accept=%q port=%q)", accept, port)
	}
	rules, err := api.talk([]string{"/ip/firewall/filter/print", "=.proplist=.id,chain,comment,dynamic"})
	if err != nil {
		return "", err
	}
	coaAt, dropAt := -1, -1
	for i, sent := range rules {
		if len(sent) == 0 || sent[0] != "!re" || sentenceAttr(sent, "chain") != "input" {
			continue
		}
		switch sentenceAttr(sent, "comment") {
		case "syntropy-coa-in":
			coaAt = i
		case "syntropy-input-final-drop":
			dropAt = i
		}
	}
	if dropAt >= 0 && coaAt > dropAt {
		return "", fmt.Errorf("CoA accept is behind the terminal input drop")
	}
	return "hotspot configuration verified for /p/" + slug + incomingNote, nil
}

func probeHotspotLocalLogin(api *apiConn) string {
	const name = "syntropy-local-login.html"
	_ = removeFileByName(api, name)
	_, err := api.talk([]string{"/tool/fetch", "=url=http://10.20.0.1/login", "=mode=http", "=dst-path=" + name, "=duration=10s"})
	if err != nil {
		return "local_login=" + oneLine(err.Error())
	}
	body, err := hotspotFileContents(api, name)
	if err != nil {
		return "local_login=" + oneLine(err.Error())
	}
	body = strings.Join(strings.Fields(body), " ")
	if len(body) > 220 {
		body = body[:220]
	}
	return "local_login=" + body
}

func inspectHotspotNetwork(api *apiConn) (string, error) {
	parts := []string{
		"bridge=" + observeRows(api, []string{"/interface/bridge/print", "?name=bridge-syntropy-hs"}, []string{"name", "disabled", "running", "vlan-filtering"}, 1),
		"ports=" + observeRows(api, []string{"/interface/bridge/port/print", "?comment=syntropy-hs-port"}, []string{"interface", "bridge", "disabled", "running"}, 12),
		"wifi=" + observeRows(api, []string{"/interface/wifi/print", "?name=wifi1"}, []string{"name", "ssid", "disabled", "running", "mode", "configuration", "configuration.ssid", "configuration.mode", "configuration.country", "security.authentication-types"}, 2),
		"hotspot=" + observeRows(api, []string{"/ip/hotspot/print", "?name=hs-syntropy"}, []string{"name", "interface", "disabled", "profile", "addresses-per-mac"}, 1),
		"profile=" + observeRows(api, []string{"/ip/hotspot/profile/print", "?name=syntropy-profile"}, []string{"use-radius", "html-directory", "dns-name", "hotspot-address"}, 1),
		"gateway=" + observeRows(api, []string{"/ip/address/print", "?comment=syntropy-hs-gw"}, []string{"address", "interface"}, 1),
		"dhcp=" + observeRows(api, []string{"/ip/dhcp-server/print", "?name=syntropy-hs"}, []string{"interface", "address-pool", "disabled"}, 1),
		"pool=" + observeRows(api, []string{"/ip/pool/print", "?name=syntropy-hs-pool"}, []string{"ranges"}, 1),
		"dns=" + observeRows(api, []string{"/ip/dns/static/print", "?name=login.hotspot"}, []string{"name", "address"}, 1),
		"nat=" + observeRows(api, []string{"/ip/firewall/nat/print", "?comment=syntropy-nat"}, []string{"action", "out-interface"}, 1),
		"input=" + observeRows(api, []string{"/ip/firewall/filter/print", "?chain=input"}, []string{"action", "comment", "protocol", "dst-port", "in-interface", "connection-state"}, 24),
		"leases=" + observeRows(api, []string{"/ip/dhcp-server/lease/print"}, []string{"address", "mac-address", "status", "host-name", "server"}, 8),
		"hotspot_hosts=" + observeRows(api, []string{"/ip/hotspot/host/print"}, []string{"mac-address", "address", "authorized", "bypassed"}, 4),
	}
	hosts, err := api.talk([]string{"/ip/hotspot/host/print"})
	if err != nil {
		return "", err
	}
	active, err := api.talk([]string{"/ip/hotspot/active/print"})
	if err != nil {
		return "", err
	}
	authorized, bypassed := 0, 0
	for _, sent := range hosts {
		if len(sent) == 0 || sent[0] != "!re" {
			continue
		}
		if sentenceAttr(sent, "authorized") == "yes" {
			authorized++
		}
		if sentenceAttr(sent, "bypassed") == "yes" {
			bypassed++
		}
	}
	parts = append(parts, fmt.Sprintf("hosts=%d authorized=%d bypassed=%d active=%d", len(allRowIDs(hosts)), authorized, bypassed, len(allRowIDs(active))), probeHotspotLocalLogin(api))
	return strings.Join(parts, "; "), nil
}

func execOp(api *apiConn, op Op) (ok bool, errMsg string, note string) {
	switch op.Action {
	case OpDisconnectSession:
		user := op.Params["user"]
		if user == "" {
			return false, "disconnect_session requires params.user", ""
		}
		query := []string{"/ip/hotspot/active/print", "?user=" + user}
		if sessionID := op.Params["session_id"]; sessionID != "" {
			query = append(query, "?session-id="+sessionID)
		}
		replies, err := api.talk(query)
		if err != nil {
			return false, err.Error(), ""
		}
		if msg := replyTrap(replies); msg != "" {
			return false, msg, ""
		}
		ids := allRowIDs(replies)
		if len(ids) == 0 {
			return true, "", "no matching active session; skipped"
		}
		words := []string{"/ip/hotspot/active/remove"}
		for _, id := range ids {
			words = append(words, "=.id="+id)
		}
		if err := expectDone(api, words); err != nil {
			return false, err.Error(), ""
		}
		return true, "", fmt.Sprintf("removed %d session(s)", len(ids))
	case OpProbeCapabilities:
		note, err := probeEdgeCapabilities(api)
		if err != nil {
			return false, note, ""
		}
		return true, "", note
	case OpRepairEdgePolicy:
		note, err := repairEdgePolicy(api)
		if err != nil {
			return false, redact(err.Error(), ""), ""
		}
		return true, "", note
	case OpEnsureHotspotHTML:
		note, err := ensureHotspotHTML(api, op)
		if err != nil {
			return false, err.Error(), ""
		}
		return true, "", note
	case OpVerifyHotspotReady:
		note, err := verifyHotspotReady(api, op)
		if err != nil {
			return false, err.Error(), ""
		}
		return true, "", note
	case OpInspectHotspot:
		note, err := inspectHotspotNetwork(api)
		if err != nil {
			return false, err.Error(), ""
		}
		return true, "", note
	case OpEnsureCoASource:
		addr := strings.TrimSpace(op.Params["address"])
		secret := op.Params["secret"]
		if addr == "" || secret == "" {
			return false, "ensure_coa_source requires address and secret", ""
		}
		// /radius add sets a secret. The edge API group was created without
		// the password and sensitive policies, and RouterOS then returns
		// "not enough permissions (9)". Grant those two policies when this
		// login is allowed to manage groups. A refusal is not fatal: the
		// named admin can still add the client, and a later login picks up
		// a grant made by hand.
		// Place the accept before touching the group. A policy set replaces the
		// whole list, and a failed print must not be reported as a missing rule.
		note, err := placeCoAInputFirst(api, addr)
		if err != nil {
			return false, redact(err.Error(), secret), ""
		}
		groupStatus, groupErr := ensureEdgeSecretPolicy(api)
		if groupErr == nil && strings.Contains(groupStatus, "group-set=ok") && api.reopen != nil {
			if err := api.reopen(); err != nil {
				groupStatus += " relogin=fail"
			} else {
				groupStatus += " relogin=ok"
			}
		}
		// Toggle accept so a previous port bind is dropped. RouterOS 7 can
		// leave the listener on the old port when only port= is changed.
		if err := expectDone(api, []string{"/radius/incoming/set", "=accept=no"}); err != nil {
			return false, redact(err.Error(), secret), ""
		}
		if err := expectDone(api, []string{"/radius/incoming/set", "=accept=yes", "=port=3799"}); err != nil {
			return false, redact(err.Error(), secret), ""
		}
		replies, err := api.talk([]string{"/radius/print", "?comment=syntropy-coa-source"})
		if err != nil {
			return false, redact(err.Error(), secret), ""
		}
		if ids := allRowIDs(replies); len(ids) > 0 {
			words := []string{"/radius/remove"}
			for _, id := range ids {
				words = append(words, "=.id="+id)
			}
			if err := expectDone(api, words); err != nil {
				return false, redact(err.Error(), secret), ""
			}
		}
		if err := expectDone(api, []string{
			"/radius/add",
			"=address=" + addr,
			"=secret=" + secret,
			"=service=login",
			"=timeout=1s",
			"=comment=syntropy-coa-source",
		}); err != nil {
			msg := err.Error()
			if groupErr != nil {
				msg = "group policy: " + groupErr.Error() + "; " + msg
			}
			return false, redact(msg, secret), ""
		}
		portNote := alignTunnelRadiusPorts(api, addr)
		obs := coaObserve(api)
		if portNote != "" {
			obs += "; " + portNote
		}
		diag := redact(note+"; "+groupStatus+"; "+userRoles(api)+"; "+obs, secret)
		// A print that cannot see the client means the secret was not stored.
		// RouterOS then discards CoA with no NAK. Do not report that as applied.
		if !strings.Contains(obs, addr+"/") || strings.Contains(obs, "incoming=trap:") {
			return false, diag, ""
		}
		return true, "", diag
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
		if msg := replyTrap(replies); msg != "" {
			return false, msg, ""
		}
		id := findRowID(replies)
		if id == "" {
			return true, "", "factory admin not found; skipped"
		}
		if err := expectDone(api, []string{"/user/set", "=.id=" + id, "=disabled=yes"}); err != nil {
			return false, err.Error(), ""
		}
		return true, "", ""
	case OpEnsureNamedAdmin:
		return ensureNamedAdmin(api, op)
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
		// A hotspot dns-name (and other RouterOS-owned rows) is dynamic.
		// /remove traps with "can't remove dynamic object" and that used to
		// abort the whole Configuration apply. Leave those rows alone.
		ids, dynamic := removableRowIDs(replies)
		if len(ids) == 0 {
			if dynamic > 0 {
				return true, "", fmt.Sprintf("left %d dynamic entry in place", dynamic)
			}
			return true, "", "no matching entries; skipped"
		}
		if err := removeRowIDs(api, op.Menu, ids); err != nil {
			if !dynamicRemoveTrap(err.Error()) {
				return false, err.Error(), ""
			}
			removed := 0
			left := dynamic
			for _, id := range ids {
				if err := removeRowIDs(api, op.Menu, []string{id}); err != nil {
					if dynamicRemoveTrap(err.Error()) {
						left++
						continue
					}
					return false, err.Error(), ""
				}
				removed++
			}
			return true, "", removeWhereNote(removed, left)
		}
		return true, "", removeWhereNote(len(ids), dynamic)
	case OpAdd:
		words := append([]string{op.Menu + "/add"}, paramWords(op.Params)...)
		if err := expectDone(api, words); err != nil {
			// A repeat apply finds the bridge, VLAN, or port already in
			// place. That is convergence. "no such item" and a bad value
			// still fail the op so the batch stops on a real miss.
			if benignAddTrap(err.Error()) {
				return true, "", "already present; left in place"
			}
			// Hotspot dns-name owns a dynamic static row with this name.
			// The same address is the result we wanted.
			if op.Menu == "/ip/dns/static" && dnsNameTaken(err.Error()) {
				return dnsStaticAlreadyServes(api, op, err.Error())
			}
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
		// An empty print is "nothing matched". A !trap is not: permissions,
		// a bad query, or a missing menu must stop the batch. Treating the
		// trap as a skip marked the set successful and continued.
		if msg := replyTrap(replies); msg != "" {
			return false, msg, ""
		}
		id := findRowID(replies)
		if id == "" {
			// Nothing matched — converge silently like on-error={} in RSC.
			return true, "", "no matching entry; skipped"
		}
		words := append([]string{op.Menu + "/set", "=.id=" + id}, params...)
		if err := expectDone(api, words); err != nil {
			// ROS 7.24 renamed /ip/service address= to available-from=; older
			// 7.x (e.g. 7.21) rejects the new name. Retry once with the alias.
			if alt, ok := renamedParamRetry(params, err.Error()); ok {
				words = append([]string{op.Menu + "/set", "=.id=" + id}, alt...)
				if err2 := expectDone(api, words); err2 == nil {
					return true, "", "applied with legacy parameter name"
				}
			}
			return false, err.Error(), ""
		}
		return true, "", ""
	default:
		return false, "unsupported action " + op.Action, ""
	}
}

// allRowIDs extracts every .id from the !re sentences of a print reply.
func redact(msg, secret string) string {
	if secret == "" {
		return msg
	}
	return strings.ReplaceAll(msg, secret, "[redacted]")
}

// removableRowIDs drops RouterOS dynamic rows. Those cannot be /remove'd.
func removableRowIDs(replies [][]string) (ids []string, dynamic int) {
	for _, sent := range replies {
		if len(sent) == 0 || sent[0] != "!re" {
			continue
		}
		id := sentenceAttr(sent, ".id")
		if id == "" {
			continue
		}
		if sentenceDynamic(sent) {
			dynamic++
			continue
		}
		ids = append(ids, id)
	}
	return ids, dynamic
}

func sentenceDynamic(sent []string) bool {
	for _, w := range sent {
		switch w {
		case "=dynamic", "=dynamic=true", "=dynamic=yes":
			return true
		}
	}
	return false
}

func dynamicRemoveTrap(msg string) bool {
	return strings.Contains(strings.ToLower(msg), "dynamic")
}

func removeRowIDs(api *apiConn, menu string, ids []string) error {
	words := []string{menu + "/remove"}
	for _, id := range ids {
		words = append(words, "=.id="+id)
	}
	return expectDone(api, words)
}

func removeWhereNote(removed, dynamic int) string {
	note := fmt.Sprintf("removed %d", removed)
	if dynamic > 0 {
		note += fmt.Sprintf("; left %d dynamic entry in place", dynamic)
	}
	return note
}

func dnsNameTaken(msg string) bool {
	m := strings.ToLower(msg)
	return strings.Contains(m, "already have such name") ||
		strings.Contains(m, "already have such entry")
}

// dnsStaticAlreadyServes accepts an add that lost the name race when the
// existing row, dynamic or not, already points at the wanted address.
func dnsStaticAlreadyServes(api *apiConn, op Op, trap string) (bool, string, string) {
	name := op.Params["name"]
	want := op.Params["address"]
	if name == "" || want == "" {
		return false, trap, ""
	}
	replies, err := api.talk([]string{op.Menu + "/print", "?name=" + name})
	if err != nil || replyTrap(replies) != "" {
		return false, trap, ""
	}
	for _, sent := range replies {
		if len(sent) == 0 || sent[0] != "!re" || sentenceAttr(sent, "name") != name {
			continue
		}
		got := sentenceAttr(sent, "address")
		if got == want {
			return true, "", "name already resolves to " + want + "; left in place"
		}
		if got != "" {
			return false, fmt.Sprintf("%s; existing address is %s", trap, got), ""
		}
	}
	return false, trap, ""
}

func namedAdminUser(name string) bool {
	const prefix = "synops-"
	if len(name) != len(prefix)+8 || !strings.HasPrefix(name, prefix) {
		return false
	}
	for _, r := range name[len(prefix):] {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return false
		}
	}
	return true
}

func ensureNamedAdmin(api *apiConn, op Op) (bool, string, string) {
	name := op.Params["name"]
	pass := op.Params["password"]
	fail := func(msg string) (bool, string, string) {
		return false, redact(msg, pass), ""
	}
	replies, err := api.talk([]string{"/user/print", "?name=" + name})
	if err != nil {
		return fail(err.Error())
	}
	if msg := replyTrap(replies); msg != "" {
		return fail(msg)
	}
	id := findRowID(replies)
	if id == "" {
		err = expectDone(api, []string{"/user/add", "=name=" + name, "=password=" + pass, "=group=full", "=comment=syntropy-admin"})
		if err == nil {
			return true, "", "named admin created"
		}
		if !strings.Contains(strings.ToLower(err.Error()), "already") {
			return fail(err.Error())
		}
		replies, err = api.talk([]string{"/user/print", "?name=" + name})
		if err != nil {
			return fail(err.Error())
		}
		if msg := replyTrap(replies); msg != "" {
			return fail(msg)
		}
		id = findRowID(replies)
		if id == "" {
			return fail("named admin was not created")
		}
	}
	if err = expectDone(api, []string{"/user/set", "=.id=" + id, "=password=" + pass, "=group=full", "=comment=syntropy-admin", "=disabled=no"}); err != nil {
		return fail(err.Error())
	}
	return true, "", "named admin installed"
}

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
func replyTrap(replies [][]string) string {
	for _, sent := range replies {
		if len(sent) == 0 || (sent[0] != "!trap" && sent[0] != "!fatal") {
			continue
		}
		msg := "routeros trap"
		for _, w := range sent[1:] {
			if strings.HasPrefix(w, "=message=") {
				msg = strings.TrimPrefix(w, "=message=")
			}
		}
		return msg
	}
	return ""
}

func sentenceAttr(sent []string, key string) string {
	prefix := "=" + key + "="
	for _, w := range sent {
		if strings.HasPrefix(w, prefix) {
			return strings.TrimPrefix(w, prefix)
		}
	}
	return ""
}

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

// benignAddTrap is a RouterOS "add" trap that means the row is already
// there. Address collisions are not included: "already have such address"
// can mean the gateway is still on the wrong interface.
func benignAddTrap(msg string) bool {
	m := strings.ToLower(msg)
	// RouterOS <=7.20 says "with such name"; 7.21 names it ("with name X").
	return strings.Contains(m, "already have interface with such name") ||
		strings.Contains(m, "already have interface with name") ||
		strings.Contains(m, "already have interface list with such name") ||
		strings.Contains(m, "already have interface list with name") ||
		strings.Contains(m, "device already added as bridge port") ||
		strings.Contains(m, "already exists")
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

// paramAliases maps a RouterOS parameter to its name on other 7.x releases.
var paramAliases = map[string]string{
	"available-from": "address",
	"address":        "available-from",
}

// renamedParamRetry rewrites params when the trap is "unknown parameter X"
// and X has a known alias on other RouterOS versions.
func renamedParamRetry(params []string, msg string) ([]string, bool) {
	m := strings.ToLower(msg)
	const marker = "unknown parameter "
	i := strings.Index(m, marker)
	if i < 0 {
		return nil, false
	}
	rest := m[i+len(marker):]
	if j := strings.IndexAny(rest, " ("); j >= 0 {
		rest = rest[:j]
	}
	alias, ok := paramAliases[rest]
	if !ok {
		return nil, false
	}
	out := make([]string, len(params))
	found := false
	for k, w := range params {
		if strings.HasPrefix(w, "="+rest+"=") {
			out[k] = "=" + alias + "=" + strings.TrimPrefix(w, "="+rest+"=")
			found = true
		} else {
			out[k] = w
		}
	}
	return out, found
}

// alignTunnelRadiusPorts fixes the hotspot RADIUS row (comment syntropy-radius)
// when it points at the hub tunnel address with non-standard ports. The hub
// DNATs only 1812/1813 to FreeRADIUS; enrolments that copied the public host
// mapping (lab 1822/1823) never delivered accounting, so sessions never
// showed online. Only the two port fields are touched; the secret is not.
func alignTunnelRadiusPorts(api *apiConn, hubAddr string) string {
	replies, err := api.talk([]string{"/radius/print", "?comment=syntropy-radius"})
	if err != nil || replyTrap(replies) != "" {
		return "radius-ports=unread"
	}
	fixed := 0
	for _, sent := range replies {
		if len(sent) == 0 || sent[0] != "!re" {
			continue
		}
		var id, address, auth, acct string
		for _, w := range sent[1:] {
			switch {
			case strings.HasPrefix(w, "=.id="):
				id = strings.TrimPrefix(w, "=.id=")
			case strings.HasPrefix(w, "=address="):
				address = strings.TrimPrefix(w, "=address=")
			case strings.HasPrefix(w, "=authentication-port="):
				auth = strings.TrimPrefix(w, "=authentication-port=")
			case strings.HasPrefix(w, "=accounting-port="):
				acct = strings.TrimPrefix(w, "=accounting-port=")
			}
		}
		if id == "" || address != hubAddr || (auth == "1812" && acct == "1813") {
			continue
		}
		if err := expectDone(api, []string{"/radius/set", "=.id=" + id,
			"=authentication-port=1812", "=accounting-port=1813"}); err != nil {
			return "radius-ports=fail"
		}
		fixed++
	}
	if fixed > 0 {
		return fmt.Sprintf("radius-ports=fixed:%d", fixed)
	}
	return ""
}
