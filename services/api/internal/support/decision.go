package support

import "strings"

// RecommendedAction is a permitted recovery the operator may run from this case.
type RecommendedAction struct {
	Action      string `json:"action"`
	Label       string `json:"label"`
	Reason      string `json:"reason"`
	OwnerOnly   bool   `json:"owner_only,omitempty"`
	NeedsReason bool   `json:"needs_reason,omitempty"`
}

func recommend(complaint string, t Timeline) []RecommendedAction {
	c := strings.ToLower(strings.TrimSpace(complaint))
	unused := voucherUnused(t)
	noUse := noMaterialUse(t)
	hasGrant := len(t.Entitlements) > 0
	hasPayment := len(t.Payments) > 0
	hasOpen := false
	hasStaleRes := false
	for _, s := range t.Sessions {
		if s.StopTime == nil {
			hasOpen = true
			break
		}
	}
	for _, r := range t.Reservations {
		if r.Status == "pending" || r.Status == "started" {
			hasStaleRes = true
			break
		}
	}

	switch {
	case strings.Contains(c, "paid but no voucher"):
		return keepActions(
			actionIf(hasGrant, RecommendedAction{Action: "retry_provision", Label: "Retry provision", Reason: "Payment exists; rewrite RADIUS for the same entitlement.", NeedsReason: false}),
			actionIf(hasGrant, RecommendedAction{Action: "retry_delivery", Label: "Retry delivery", Reason: "Resend reconnect instructions for the same payment. Do not charge again.", NeedsReason: true}),
		)
	case strings.Contains(c, "already used"):
		return keepActions(
			actionIf(hasGrant, RecommendedAction{Action: "retry_delivery", Label: "Resume same device", Reason: "Same customer and device: resend already-authorized access.", NeedsReason: true}),
			actionIf(hasGrant, RecommendedAction{Action: "transfer_device", Label: "Transfer to verified device", Reason: "Different verified device: takeover the grant without rotating credentials.", NeedsReason: true}),
			actionIf(hasGrant && noUse, RecommendedAction{Action: "replace_voucher", Label: "Replace unused grant", Reason: "Unauthorized use with no material traffic: void and issue a linked replacement.", OwnerOnly: true, NeedsReason: true}),
		)
	case strings.Contains(c, "expired before first use"):
		return keepActions(
			actionIf(unused || noUse, RecommendedAction{Action: "replace_voucher", Label: "Replace unused voucher", Reason: "No access history to preserve; void and link a replacement. Do not rewrite the original row.", OwnerOnly: true, NeedsReason: true}),
		)
	case strings.Contains(c, "expired earlier"):
		return []RecommendedAction{{Action: "credit", Label: "Apply time credit", Reason: "Explain the activation clock, then credit only for proven outage or written goodwill.", OwnerOnly: true, NeedsReason: true}}
	case strings.Contains(c, "new phone") || strings.Contains(c, "phone was reset") || strings.Contains(c, "mac changed") || strings.Contains(c, "random mac"):
		return keepActions(
			actionIf(hasGrant, RecommendedAction{Action: "transfer_device", Label: "Transfer device", Reason: "Move the verified grant onto the new MAC and end only the old session.", NeedsReason: true}),
			actionIf(hasGrant, RecommendedAction{Action: "retry_delivery", Label: "Retry delivery", Reason: "Customer still has the same entitlement; do not issue a second voucher.", NeedsReason: true}),
		)
	case strings.Contains(c, "disconnect"):
		return keepActions(
			actionIf(hasOpen, RecommendedAction{Action: "disconnect", Label: "Disconnect chosen session", Reason: "Fix the network or policy cause; target one session. Do not issue a new voucher.", NeedsReason: true}),
		)
	case strings.Contains(c, "no internet") || strings.Contains(c, "cannot browse"):
		return []RecommendedAction{{Action: "case.note", Label: "Record network diagnosis", Reason: "WAN, DNS, NAT, or captive forwarding. Voucher replacement is not an edge-connectivity fix.", NeedsReason: true}}
	case strings.Contains(c, "idle") || strings.Contains(c, "offline while"):
		return []RecommendedAction{{Action: "case.note", Label: "Correct the customer statement", Reason: "Preserve raw accounting. Do not disconnect a working session because the UI was stale.", NeedsReason: true}}
	case strings.Contains(c, "usage is wrong"):
		return []RecommendedAction{{Action: "credit", Label: "Append usage adjustment", Reason: "Reconcile a demonstrated error with an audited credit. Otherwise present uncertainty.", OwnerOnly: true, NeedsReason: true}}
	case strings.Contains(c, "old active session") || strings.Contains(c, "maximum devices"):
		return keepActions(
			actionIf(hasStaleRes, RecommendedAction{Action: "release_reservation", Label: "Release stale slot", Reason: "Free a proven stale reservation without touching fresh accounting.", NeedsReason: true}),
			actionIf(hasOpen, RecommendedAction{Action: "disconnect", Label: "Disconnect chosen device", Reason: "End one exact session. Do not raise device limits silently.", NeedsReason: true}),
			actionIf(hasGrant, RecommendedAction{Action: "transfer_device", Label: "Verified transfer", Reason: "Move the grant onto the customer's current device.", NeedsReason: true}),
		)
	case strings.Contains(c, "wrong site") || strings.Contains(c, "wrong voucher"):
		return keepActions(
			actionIf(unused || noUse, RecommendedAction{Action: "replace_voucher", Label: "Replace unused code", Reason: "Revoke-and-link a replacement. Never silently rewrite router history.", OwnerOnly: true, NeedsReason: true}),
		)
	case strings.Contains(c, "refund") || strings.Contains(c, "replacement") || strings.Contains(c, "data or time"):
		return keepActions(
			actionIf(hasGrant, RecommendedAction{Action: "credit", Label: "Service credit", Reason: "Time or data credit is separate from money movement.", OwnerOnly: true, NeedsReason: true}),
			actionIf(unused || noUse, RecommendedAction{Action: "replace_voucher", Label: "Access replacement", Reason: "Issue a linked voucher. Do not post a refund here.", OwnerOnly: true, NeedsReason: true}),
			actionIf(hasPayment, RecommendedAction{Action: "refund_request", Label: "Record refund request", Reason: "Queue a finance request. Provider evidence still posts the refund.", OwnerOnly: true, NeedsReason: true}),
		)
	default:
		return keepActions(
			actionIf(hasGrant, RecommendedAction{Action: "retry_delivery", Label: "Retry delivery", Reason: "Show the exact safe reason first. Never begin by resetting usage.", NeedsReason: true}),
			actionIf(hasGrant, RecommendedAction{Action: "retry_provision", Label: "Retry provision", Reason: "Replay RADIUS for the same entitlement when Access or Start is missing.", NeedsReason: false}),
			actionIf(unused || noUse, RecommendedAction{Action: "replace_voucher", Label: "Replace unused voucher", Reason: "Only after classifying unknown, void, wrong site, or device lock.", OwnerOnly: true, NeedsReason: true}),
		)
	}
}

func voucherUnused(t Timeline) bool {
	status, _ := t.Voucher["status"].(string)
	return status == "unused"
}

func noMaterialUse(t Timeline) bool {
	if len(t.Entitlements) == 0 {
		return voucherUnused(t)
	}
	for _, e := range t.Entitlements {
		if e.BytesUsed > 0 || e.BytesClosed > 0 {
			return false
		}
	}
	for _, s := range t.Sessions {
		if s.InputOctets > 0 || s.OutputOctets > 0 {
			return false
		}
	}
	return true
}

func actionIf(ok bool, a RecommendedAction) RecommendedAction {
	if !ok {
		return RecommendedAction{}
	}
	return a
}

func keepActions(items ...RecommendedAction) []RecommendedAction {
	out := make([]RecommendedAction, 0, len(items))
	for _, item := range items {
		if item.Action != "" {
			out = append(out, item)
		}
	}
	if len(out) == 0 {
		return []RecommendedAction{{Action: "case.note", Label: "Record diagnosis", Reason: "No automated recovery matches the current evidence.", NeedsReason: true}}
	}
	return out
}
