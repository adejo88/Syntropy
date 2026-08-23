package fleet

import "encoding/json"

// AntiSharingEnabled reports whether desired_network_config has hotspot.anti_sharing.
func AntiSharingEnabled(desired json.RawMessage) bool {
	if len(desired) == 0 {
		return false
	}
	var m struct {
		Hotspot struct {
			AntiSharing bool `json:"anti_sharing"`
		} `json:"hotspot"`
	}
	if json.Unmarshal(desired, &m) != nil {
		return false
	}
	return m.Hotspot.AntiSharing
}

// RenderRebootRSC is a paste-once RouterOS reboot. It does not reset configuration.
func RenderRebootRSC() string {
	return "# Syntropy reboot — paste in New Terminal\n" +
		"# Router will drop WireGuard for ~30–90s then reconnect.\n" +
		":log warning \"SYNTROPY: scheduled reboot\"\n" +
		":delay 2s\n" +
		"/system reboot\n"
}

// CanHardDeleteRouter is true only when the NAS has no entitlements and no payment intents.
func CanHardDeleteRouter(entitlementCount, paymentIntentCount int64) bool {
	return entitlementCount == 0 && paymentIntentCount == 0
}
