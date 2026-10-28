package ratelimit

import (
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/metrics"
)

// Public write limits are process-local, which matches this VPS: one API
// process. A second API replica would not share these buckets and would need
// a shared store. Do not add one now.
//
// Keys are the organization id resolved by the server (router slug or
// enrollment token), never a body field.
var (
	// IntentOrg is POST /v1/portal/intents: 60 per 10 minutes per org.
	IntentOrg = New(60, 10*time.Minute)
	// IntentIP is POST /v1/portal/intents: 30 per hour per client IP,
	// beside the org cap. httpx.ClientIP is best-effort behind Caddy.
	IntentIP = New(30, time.Hour)
	// RedeemOrg is POST /v1/portal/redeem and /portal/voucher/redeem:
	// 600 per 10 minutes per org, on top of the code backoff and the
	// per-IP failure limiter.
	RedeemOrg = New(600, 10*time.Minute)
	// EnrollOrg is POST /v1/edge/enroll: 30 per hour per org, counted only
	// after the token has resolved an organization, on top of 30/minute per IP.
	EnrollOrg = New(30, time.Hour)
)

func orgKey(org uuid.UUID) string {
	return "org:" + org.String()
}

func allowOrg(lim *Limiter, route string, org uuid.UUID) bool {
	if org == uuid.Nil || lim == nil {
		return true
	}
	if lim.Allow(orgKey(org)) {
		return true
	}
	metrics.NoteRateLimitDenied(route, "org")
	return false
}

// AllowIntentOrg counts one portal checkout for the resolved organization.
func AllowIntentOrg(org uuid.UUID) bool {
	return allowOrg(IntentOrg, "portal/intents", org)
}

// AllowIntentIP counts one portal checkout for the observed client address.
// An empty address is not collapsed onto one shared key.
func AllowIntentIP(ip string) bool {
	ip = strings.TrimSpace(ip)
	if ip == "" || IntentIP == nil {
		return true
	}
	if IntentIP.Allow("ip:" + ip) {
		return true
	}
	metrics.NoteRateLimitDenied("portal/intents", "ip")
	return false
}

// AllowRedeemOrg counts one voucher redeem for the resolved organization.
func AllowRedeemOrg(org uuid.UUID) bool {
	return allowOrg(RedeemOrg, "portal/redeem", org)
}

// AllowEnrollOrg counts one enrollment for the organization the token resolved.
func AllowEnrollOrg(org uuid.UUID) bool {
	return allowOrg(EnrollOrg, "edge/enroll", org)
}
