package fleet

// Fake hub-agent + fake RouterOS used by the connect / Configuration
// simulation. The fake mirrors hub-agent's wire contract (peers, wg status,
// wg peers, ros/exec) and its exec semantics (deny-by-default menus read
// from the real hub-agent source, remove_where by print+remove, add with the
// same benign-duplicate rules, set-by-match, stop at first failure).

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeRow map[string]string

type fakeRouter struct {
	user, pass  string
	groupPolicy string
	rows        map[string][]fakeRow
}

func (r *fakeRouter) matches(row fakeRow, match map[string]string) bool {
	for k, v := range match {
		if row[k] != v {
			return false
		}
	}
	return true
}

type fakeHub struct {
	t   *testing.T
	srv *httptest.Server
	mu  sync.Mutex

	hubKey     string
	allowed    map[string]bool
	failPeers  bool
	handshake  bool
	failMenu   string // trap any op on this menu
	truncateTo int    // >0: answer only this many results, all OK

	peers   map[string]map[string]any // pubkey -> upsert body
	router  *fakeRouter
	execs   []fakeExecCall
	removed []string
}

type fakeExecCall struct {
	PeerIP, User, Pass string
	Ops                []ConfigOp
}

// hubAllowedMenus reads hub-agent's allowedMenus from source so the fake
// cannot drift from the real deny-by-default list.
func hubAllowedMenus(t *testing.T) map[string]bool {
	t.Helper()
	src, err := os.ReadFile(filepath.Join("..", "..", "..", "hub-agent", "internal", "ros", "exec.go"))
	if err != nil {
		t.Fatalf("hub-agent source: %v", err)
	}
	s := string(src)
	start := strings.Index(s, "var allowedMenus = map[string]struct{}{")
	end := strings.Index(s[start:], "\n}\n")
	if start < 0 || end < 0 {
		t.Fatal("allowedMenus block not found")
	}
	out := map[string]bool{}
	for _, m := range regexp.MustCompile(`"(/[a-z0-9/-]+)"`).FindAllStringSubmatch(s[start:start+end], -1) {
		out[m[1]] = true
	}
	if len(out) < 40 {
		t.Fatalf("parsed only %d hub menus", len(out))
	}
	return out
}

func newFakeHub(t *testing.T, hubKey string) *fakeHub {
	h := &fakeHub{t: t, hubKey: hubKey, allowed: hubAllowedMenus(t), peers: map[string]map[string]any{}}
	mux := http.NewServeMux()
	mux.HandleFunc("/internal/v1/peers", h.handlePeers)
	mux.HandleFunc("/internal/v1/peers/", h.handlePeerDelete)
	mux.HandleFunc("/internal/v1/wg/status", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"public_key": h.hubKey})
	})
	mux.HandleFunc("/internal/v1/wg/peers", h.handleLivePeers)
	mux.HandleFunc("/internal/v1/ros/exec", h.handleExec)
	h.srv = httptest.NewServer(mux)
	t.Cleanup(h.srv.Close)
	return h
}

func (h *fakeHub) client() *HubClient { return NewHubClient(h.srv.URL, "fake-hub-token") }

func (h *fakeHub) handlePeers(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if r.Method != http.MethodPut && r.Method != http.MethodPost {
		_ = json.NewEncoder(w).Encode(map[string]any{"items": []any{}})
		return
	}
	if h.failPeers {
		http.Error(w, `{"error":{"code":"WG_APPLY_FAILED","message":"wg set failed"}}`, http.StatusBadGateway)
		return
	}
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "bad json", http.StatusBadRequest)
		return
	}
	h.peers[fmt.Sprint(body["public_key"])] = body
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{}`))
}

func (h *fakeHub) handlePeerDelete(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()
	key := strings.TrimPrefix(r.URL.Path, "/internal/v1/peers/")
	h.removed = append(h.removed, key)
	delete(h.peers, key)
	w.WriteHeader(http.StatusNoContent)
}

func (h *fakeHub) handleLivePeers(w http.ResponseWriter, _ *http.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()
	var items []LivePeer
	for k := range h.peers {
		lp := LivePeer{PublicKey: k}
		if h.handshake {
			now := time.Now().UTC().Add(-5 * time.Second)
			lp.LastHandshakeAt = &now
			lp.Online = true
		}
		items = append(items, lp)
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"items": items})
}

func (h *fakeHub) handleExec(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()
	var body struct {
		PeerIP   string     `json:"peer_ip"`
		User     string     `json:"user"`
		Password string     `json:"password"`
		Ops      []ConfigOp `json:"ops"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "bad json", http.StatusBadRequest)
		return
	}
	h.execs = append(h.execs, fakeExecCall{body.PeerIP, body.User, body.Password, body.Ops})
	// Same up-front validation as hub-agent ValidateOps.
	for i, op := range body.Ops {
		if err := h.validate(op); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": "MENU_FORBIDDEN", "message": fmt.Sprintf("op %d: %v", i, err)}})
			return
		}
	}
	rt := h.router
	if rt == nil || body.User != rt.user || body.Password != rt.pass {
		w.WriteHeader(http.StatusBadGateway)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": "ROS_API_FAILED", "message": "ros login: invalid user name or password (6)"}})
		return
	}
	var results []HubOpResult
	for i, op := range body.Ops {
		if h.truncateTo > 0 && i >= h.truncateTo {
			break
		}
		res := HubOpResult{Index: i, Menu: op.Menu, Action: op.Action, OK: true}
		ok, msg := h.exec(rt, op)
		if !ok && op.Optional {
			ok, res.Note = true, "optional op failed: "+msg
		}
		res.OK = ok
		if ok && res.Note == "" {
			res.Note = msg
		}
		if !ok {
			res.Error = msg
		}
		results = append(results, res)
		if !ok {
			break
		}
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"peer_ip": body.PeerIP, "results": results})
}

func (h *fakeHub) validate(op ConfigOp) error {
	switch op.Action {
	case OpActionDisableFactoryAdmin, OpActionDisconnectSession, OpActionEnsureCoASource,
		OpActionProbeCapabilities, OpActionRepairEdgePolicy, OpActionEnsureHotspotHTML, OpActionVerifyHotspotReady,
		OpActionEnsureNamedAdmin:
		return nil
	}
	if op.Menu == "/radius" {
		c := op.Params["comment"]
		if op.Action == "remove_where" {
			c = op.Match["comment"]
		}
		if c != "syntropy-radius" && c != "syntropy-coa-source" {
			return fmt.Errorf("menu /radius forbidden outside syntropy-owned rows")
		}
		return nil
	}
	if !h.allowed[op.Menu] {
		return fmt.Errorf("menu %q forbidden", op.Menu)
	}
	return nil
}

var fakeNamedMenus = map[string]string{
	"/interface/list":                "failure: already have interface list with such name",
	"/interface/bridge":              "failure: already have interface with such name",
	"/interface/vlan":                "failure: already have interface with such name",
	"/ip/pool":                       "failure: already have such name",
	"/ip/hotspot":                    "failure: already have such name",
	"/ip/hotspot/profile":            "failure: already have such name",
	"/ip/hotspot/user/profile":       "failure: already have such name",
	"/ip/dhcp-server":                "failure: already have such name",
	"/ppp/profile":                   "failure: already have such name",
	"/interface/pppoe-server/server": "failure: already have such service",
}

// benign mirrors hub-agent benignAddTrap.
func fakeBenign(msg string) bool {
	m := strings.ToLower(msg)
	return strings.Contains(m, "already have interface with such name") ||
		strings.Contains(m, "already have interface list with such name") ||
		strings.Contains(m, "device already added as bridge port") ||
		strings.Contains(m, "already exists")
}

func (h *fakeHub) exec(rt *fakeRouter, op ConfigOp) (bool, string) {
	if h.failMenu != "" && op.Menu == h.failMenu {
		return false, "failure: simulated RouterOS trap on " + op.Menu
	}
	switch op.Action {
	case OpActionProbeCapabilities:
		return true, "group=" + fakePolicyFlags(rt.groupPolicy) + "; api_disabled=false"
	case OpActionEnsureHotspotHTML, OpActionVerifyHotspotReady:
		return true, "verified"
	case OpActionRepairEdgePolicy:
		if !strings.Contains(","+rt.groupPolicy+",", ",policy,") {
			return false, "not enough permissions (9)"
		}
		rt.groupPolicy = "read,write,api,test,reboot,password,sensitive,policy,ftp,!local,!telnet,!ssh,!web"
		return true, "group=" + fakePolicyFlags(rt.groupPolicy) + " repaired"
	case OpActionDisableFactoryAdmin, OpActionDisconnectSession, OpActionEnsureNamedAdmin:
		return true, ""
	case OpActionEnsureCoASource:
		rt.rows["/radius"] = append(h.filter(rt, "/radius", map[string]string{"comment": "syntropy-coa-source"}, true),
			fakeRow{"address": op.Params["address"], "comment": "syntropy-coa-source"})
		return true, ""
	case "reboot":
		return true, ""
	case "remove_where":
		// RouterOS refuses to remove a hotspot profile a server still uses.
		if op.Menu == "/ip/hotspot/profile" {
			for _, p := range h.filter(rt, op.Menu, op.Match, false) {
				for _, srv := range rt.rows["/ip/hotspot"] {
					if srv["profile"] == p["name"] {
						return false, "failure: profile is in use"
					}
				}
			}
		}
		rt.rows[op.Menu] = h.filter(rt, op.Menu, op.Match, true)
		return true, ""
	case "set":
		return true, ""
	case "add":
		if op.Menu == "/radius" && !strings.Contains(","+rt.groupPolicy+",", ",sensitive,") {
			return false, "not enough permissions (9)"
		}
		row := fakeRow{}
		for k, v := range op.Params {
			row[k] = v
		}
		if dupMsg, named := fakeNamedMenus[op.Menu]; named && row["name"] != "" {
			for _, ex := range rt.rows[op.Menu] {
				if ex["name"] == row["name"] {
					if fakeBenign(dupMsg) {
						return true, ""
					}
					return false, dupMsg
				}
			}
		}
		switch op.Menu {
		case "/interface/list/member":
			for _, ex := range rt.rows[op.Menu] {
				if ex["list"] == row["list"] && ex["interface"] == row["interface"] {
					return false, "failure: already have such entry"
				}
			}
		case "/interface/bridge/port":
			for _, ex := range rt.rows[op.Menu] {
				if ex["interface"] == row["interface"] {
					return true, "" // benign: device already added as bridge port
				}
			}
		case "/ip/address":
			for _, ex := range rt.rows[op.Menu] {
				if ex["address"] == row["address"] {
					return false, "failure: already have such address"
				}
			}
		}
		rt.rows[op.Menu] = append(rt.rows[op.Menu], row)
		return true, ""
	}
	return false, "unsupported action " + op.Action
}

// filter returns the rows of menu that do NOT match (drop=true) or do match.
// fakePolicyFlags matches hub-agent policyFlags, including test and reboot.
func fakePolicyFlags(list string) string {
	var have []string
	for _, name := range []string{"read", "write", "api", "test", "reboot", "password", "sensitive", "policy", "ftp"} {
		if strings.Contains(","+list+",", ","+name+",") {
			have = append(have, name)
		}
	}
	if len(have) == 0 {
		return "none"
	}
	return strings.Join(have, "|")
}

func (h *fakeHub) filter(rt *fakeRouter, menu string, match map[string]string, drop bool) []fakeRow {
	var keep []fakeRow
	for _, row := range rt.rows[menu] {
		if rt.matches(row, match) != drop {
			keep = append(keep, row)
		}
	}
	return keep
}

// duplicateComments lists syntropy-* comments that appear more than once in a
// menu — a non-idempotent re-apply.
func (rt *fakeRouter) duplicateComments() []string {
	var dups []string
	for menu, rows := range rt.rows {
		seen := map[string]int{}
		for _, r := range rows {
			if c := r["comment"]; strings.HasPrefix(c, "syntropy-") {
				// Same comment on different interfaces/names is legitimate
				// (one row per hotspot port); identical identity is not.
				seen[c+"|"+r["interface"]+"|"+r["name"]+"|"+r["list"]+"|"+r["address"]+"|"+r["chain"]]++
			}
		}
		for c, n := range seen {
			if n > 1 {
				dups = append(dups, fmt.Sprintf("%s %s x%d", menu, c, n))
			}
		}
	}
	sort.Strings(dups)
	return dups
}

func (rt *fakeRouter) count() int {
	n := 0
	for _, rows := range rt.rows {
		n += len(rows)
	}
	return n
}
