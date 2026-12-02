package fleet

import (
	"fmt"
	"strings"
)

// Input-chain safety (2026-12-02, 173 spare router): the staged Connect script
// installs only the WireGuard listen accept. The Hotspot & PPPoE plan then
// appended syntropy-input-final-drop with no established/related accept and no
// tunnel management accept, so the router dropped the replies to its own
// traffic (DHCP renew, DNS, NTP, fetch) and the hub API session died at op 112.
// Every plan that installs the terminal drop now carries these accepts first,
// and ValidateInputChainPlan refuses any plan that does not.

const (
	commentInputFinalDrop = "syntropy-input-final-drop"
	commentInputEst       = "syntropy-input-est"
	commentInputInvalid   = "syntropy-input-invalid"
	commentICMPWG         = "syntropy-icmp-wg"
	commentMgmtWG         = "syntropy-mgmt-wg"
	commentMgmtLocal      = "syntropy-mgmt-local"
	commentWANDHCP        = "syntropy-wan-dhcp"
	commentInputICMP      = "syntropy-input-icmp"
)

// inputMgmtAcceptOps removes the terminal drop first (so nothing is dropped
// while the accepts are rebuilt), then re-adds, in order: established/related/
// untracked accept, invalid drop, tunnel ICMP + management (API/Winbox/SSH)
// accepts, the local OOB management accept, DHCP-client replies and ICMP.
// RouterOS appends on add, so these end up ahead of a drop added later.
func inputMgmtAcceptOps() []ConfigOp {
	filter := "/ip/firewall/filter"
	ops := []ConfigOp{rmWhere(filter, map[string]string{"comment": commentInputFinalDrop})}
	for _, c := range []string{commentInputEst, commentInputInvalid, commentICMPWG, commentMgmtWG, commentMgmtLocal, commentWANDHCP, commentInputICMP} {
		ops = append(ops, rmWhere(filter, map[string]string{"comment": c}))
	}
	ops = append(ops,
		addOp(filter, map[string]string{"chain": "input", "action": "accept", "connection-state": "established,related,untracked", "comment": commentInputEst}),
		addOp(filter, map[string]string{"chain": "input", "action": "drop", "connection-state": "invalid", "comment": commentInputInvalid}),
		addOp(filter, map[string]string{"chain": "input", "action": "accept", "protocol": "icmp", "in-interface": "wg-syntropy", "comment": commentICMPWG}),
		addOp(filter, map[string]string{"chain": "input", "action": "accept", "protocol": "tcp", "dst-port": "22,8291,8728,8729", "in-interface": "wg-syntropy", "comment": commentMgmtWG}),
		addOp(filter, map[string]string{"chain": "input", "action": "accept", "protocol": "tcp", "dst-port": "22,8291,8728,8729", "src-address": "192.168.88.0/24", "comment": commentMgmtLocal}),
		addOp(filter, map[string]string{"chain": "input", "action": "accept", "protocol": "udp", "src-port": "67", "dst-port": "68", "comment": commentWANDHCP}),
		addOp(filter, map[string]string{"chain": "input", "action": "accept", "protocol": "icmp", "comment": commentInputICMP}),
	)
	return ops
}

// terminalInputDropOp is the input-chain drop. It must be the last input add
// of a plan, after inputMgmtAcceptOps.
func terminalInputDropOp() ConfigOp {
	return addOp("/ip/firewall/filter", map[string]string{"chain": "input", "action": "drop", "comment": commentInputFinalDrop})
}

func isInputFilterAdd(op ConfigOp) bool {
	return op.Menu == "/ip/firewall/filter" && op.Action == OpActionAdd && op.Params["chain"] == "input"
}

func isTerminalInputDrop(op ConfigOp) bool {
	return isInputFilterAdd(op) && op.Params["action"] == "drop" && op.Params["connection-state"] == "" &&
		op.Params["protocol"] == "" && op.Params["in-interface"] == "" && op.Params["src-address"] == ""
}

// ValidateInputChainPlan refuses a plan that could lock the router out: a
// terminal input drop must follow, in the same batch, a non-optional
// established/related accept and a non-optional tunnel API accept, and it must
// be the last input-chain add (a later accept would sit behind it).
func ValidateInputChainPlan(ops []ConfigOp) error {
	est, mgmt := false, false
	dropAt := -1
	for i, op := range ops {
		if op.Menu == "/ip/firewall/filter" && op.Action == OpActionRemoveWhere && dropAt >= 0 {
			switch op.Match["comment"] {
			case commentInputEst, commentMgmtWG:
				return fmt.Errorf("op %d removes %s after the terminal input drop", i, op.Match["comment"])
			}
		}
		if !isInputFilterAdd(op) {
			continue
		}
		if dropAt >= 0 {
			return fmt.Errorf("op %d adds an input rule after the terminal input drop (op %d); it would never match", i, dropAt)
		}
		p := op.Params
		if p["action"] == "accept" && !op.Optional && strings.Contains(p["connection-state"], "established") {
			est = true
		}
		if p["action"] == "accept" && !op.Optional && p["in-interface"] == "wg-syntropy" && portListHas(p["dst-port"], 8728) {
			mgmt = true
		}
		if isTerminalInputDrop(op) {
			if !est {
				return fmt.Errorf("op %d adds the terminal input drop without an established/related accept before it", i)
			}
			if !mgmt {
				return fmt.Errorf("op %d adds the terminal input drop without a tunnel API (8728) accept before it", i)
			}
			dropAt = i
		}
	}
	return nil
}

// portListHas reports whether a RouterOS port list ("22,8291,8728-8729")
// contains port.
func portListHas(list string, port int) bool {
	for _, part := range strings.Split(list, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		lo, hi := part, part
		if i := strings.Index(part, "-"); i > 0 {
			lo, hi = part[:i], part[i+1:]
		}
		var a, b int
		if _, err := fmt.Sscanf(lo, "%d", &a); err != nil {
			continue
		}
		if _, err := fmt.Sscanf(hi, "%d", &b); err != nil {
			continue
		}
		if port >= a && port <= b {
			return true
		}
	}
	return false
}
