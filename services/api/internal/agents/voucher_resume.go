package agents

import (
	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/radiuswriter"
)

// VoucherGrant is one existing entitlement for a shared voucher code.
type VoucherGrant struct {
	ID      uuid.UUID
	MAC     string
	Valid   bool // active and still inside time and quota
	Pending bool // provision not finished yet
}

// PickVoucherResume chooses an existing grant for this phone instead of burning another redemption.
// The same MAC resumes. A new MAC does not. With no MAC, resume only when exactly one grant matches.
func PickVoucherResume(grants []VoucherGrant, mac string) (uuid.UUID, bool) {
	norm := radiuswriter.NormalizeMAC(mac)
	var valid, pending []VoucherGrant
	for _, g := range grants {
		if g.Valid {
			valid = append(valid, g)
		}
		if g.Pending {
			pending = append(pending, g)
		}
	}
	if id, ok := pickOne(valid, norm); ok {
		return id, true
	}
	return pickOne(pending, norm)
}

// MACBindingAllowsResume is the single-grant twin of pickOne's rule: a session
// that has already claimed a device is only resumed by that device. An empty
// value on either side means "no device learned", which neither claims nor
// loses the binding.
func MACBindingAllowsResume(boundMAC, presentedMAC string) bool {
	bound := radiuswriter.NormalizeMAC(boundMAC)
	presented := radiuswriter.NormalizeMAC(presentedMAC)
	if bound == "" || presented == "" {
		return true
	}
	return bound == presented
}

func pickOne(list []VoucherGrant, mac string) (uuid.UUID, bool) {
	if mac != "" {
		for _, g := range list {
			if radiuswriter.NormalizeMAC(g.MAC) == mac {
				return g.ID, true
			}
		}
		return uuid.Nil, false
	}
	if len(list) == 1 {
		return list[0].ID, true
	}
	return uuid.Nil, false
}
