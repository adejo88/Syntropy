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
	// PurposeRouterAdmin binds the per-router named admin password (RB-08).
	PurposeRouterAdmin = "router_admin"
	// PurposeBootstrapArtifact seals bootstrap .rsc renders at rest (RB-12).
	PurposeBootstrapArtifact = "bootstrap_artifact"
	// PurposeStage2Spec seals an immutable Stage 2 apply snapshot.
	PurposeStage2Spec = "stage2_spec"
)

// AAD is org_id||purpose. Decrypt fails if either field is swapped.
func AAD(orgID uuid.UUID, purpose string) []byte {
	return []byte(orgID.String() + "||" + purpose)
}
