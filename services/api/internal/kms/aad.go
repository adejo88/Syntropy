package kms

import "github.com/google/uuid"

// Purpose strings bind ciphertext to a single use (AES-GCM AAD).
const (
	PurposePaystack        = "paystack"
	PurposeCommsTermii     = "comms_termii"
	PurposeCommsWhatsApp   = "comms_whatsapp"
	PurposeCommsTelegram   = "comms_telegram"
	PurposeProviderSecrets = "provider_secrets"
	PurposeRadiusSecret    = "radius_secret"
	PurposeVoucher         = "voucher"
	PurposeROSAPI          = "ros_api"
	PurposeMACAuth         = "mac_auth"
)

// AAD is org_id||purpose. Decrypt fails if either field is swapped.
func AAD(orgID uuid.UUID, purpose string) []byte {
	return []byte(orgID.String() + "||" + purpose)
}
