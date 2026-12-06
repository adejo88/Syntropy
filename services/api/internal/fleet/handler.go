package fleet

import (
	"time"

	"encoding/json"
	"errors"
	"github.com/salanium/syntropy/services/api/internal/ratelimit"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
	"github.com/salanium/syntropy/services/api/internal/platform/middleware"
	"github.com/salanium/syntropy/services/api/internal/platformbilling"
)

// Handler serves fleet routes.
type Handler struct{ svc *Service }

// NewHandler constructs fleet Handler.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) ListSites(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	items, err := h.svc.ListSites(r.Context(), c.OrgID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "list sites failed")
		return
	}
	if items == nil {
		items = []Site{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) CreateSite(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	var req struct {
		Name     string `json:"name"`
		Timezone string `json:"timezone"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid json")
		return
	}
	site, err := h.svc.CreateSite(r.Context(), c.OrgID, c.Role, req.Name, req.Timezone)
	if err != nil {
		writeFleetErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, site)
}

func (h *Handler) ListRouters(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	var siteID *uuid.UUID
	if s := r.URL.Query().Get("site_id"); s != "" {
		id, err := uuid.Parse(s)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid site_id")
			return
		}
		siteID = &id
	}
	items, err := h.svc.ListRouters(r.Context(), c.OrgID, siteID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "list routers failed")
		return
	}
	if items == nil {
		items = []Router{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) CreateRouter(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	var req struct {
		SiteID              string `json:"site_id"`
		Name                string `json:"name"`
		PortalSlug          string `json:"portal_slug"`
		EnforcementMode     string `json:"enforcement_mode"`
		HotspotLoginBaseURL string `json:"hotspot_login_base_url"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid json")
		return
	}
	siteID, err := uuid.Parse(req.SiteID)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "site_id required")
		return
	}
	rt, err := h.svc.CreateRouter(r.Context(), c.OrgID, c.UserID, c.Role, CreateRouterRequest{
		SiteID: siteID, Name: req.Name, PortalSlug: req.PortalSlug,
		EnforcementMode: req.EnforcementMode, HotspotLoginBaseURL: req.HotspotLoginBaseURL,
	})
	if err != nil {
		writeFleetErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, rt)
}

func (h *Handler) GetRouter(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "routerId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid router id")
		return
	}
	rt, err := h.svc.GetRouter(r.Context(), c.OrgID, id)
	if err != nil {
		writeFleetErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, rt)
}

// EdgeEnroll handles POST /v1/edge/enroll (public, no JWT — auth is the
// single-use enrollment token in the body). The request is the seed script's
// JSON POST; the response is deliberately flat key=value text the RouterOS
// script parses into globals (EN-14). Every failure is the same generic
// rejection so the endpoint cannot probe state (EN-19).
func (h *Handler) EdgeEnroll(w http.ResponseWriter, r *http.Request) {
	var in EnrollRequest
	if err := httpx.DecodeJSON(r, &in); err != nil {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("error=ENROLL_REJECTED\n"))
		return
	}
	body, err := h.svc.EnrollEdge(r.Context(), in)
	if errors.Is(err, ErrBootstrapFrozen) {
		// Do not build enrollResponseData. The token stays unconsumed.
		httpx.WriteError(w, http.StatusConflict, "BOOTSTRAP_FROZEN", "Bootstrap is frozen for this router")
		return
	}
	if err != nil {
		// Include the machine-readable reason so the seed script and operator
		// can see exactly which check failed.
		reason := "ENROLL_REJECTED"
		var rej EnrollRejection
		if errors.As(err, &rej) {
			reason = rej.Reason
		} else {
			// Token, key, and mismatch failures are logged in reject(). A raw
			// database error is not, and it still has to surface as the same
			// device-facing code.
			slog.Error("enrollment failed", "error", err, "component", "fleet")
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("error=" + reason + "\n"))
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(body))
}

// EdgeCACert handles GET /pki/syntropy-root.crt (public, no JWT). Routers
// fetch the trust anchor once (TOFU) during bootstrap step 0b and then
// validate every subsequent fetch against it (EN-01). 404 when no CA file is
// configured — renders then never emit check-certificate=yes, so this endpoint
// and the render decision can never disagree.
func (h *Handler) EdgeCACert(w http.ResponseWriter, r *http.Request) {
	pemBytes := h.svc.EdgeCACertPEM()
	if len(pemBytes) == 0 {
		httpx.WriteError(w, http.StatusNotFound, "PKI_NOT_CONFIGURED", "no router CA configured")
		return
	}
	w.Header().Set("Content-Type", "application/x-pem-file")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(pemBytes)
}

// FetchBootstrapRSC handles GET /v1/bootstrap/{token}/rsc (public zero-touch download).
// ConfirmStage1 handles GET /v1/bootstrap/{token}/confirm (public, polled by stage 1).
// Always 200 with a flat status= body so RouterOS /tool fetch keeps the payload,
// except BOOTSTRAP_FROZEN which stays 409.
func (h *Handler) ConfirmStage1(w http.ResponseWriter, r *http.Request) {
	token := chi.URLParam(r, "token")
	out, err := h.svc.ConfirmStage1(r.Context(), token)
	if err != nil {
		if errors.Is(err, ErrBootstrapFrozen) {
			httpx.WriteError(w, http.StatusConflict, "BOOTSTRAP_FROZEN", "Bootstrap is frozen for this router")
			return
		}
		slog.Error("stage1 confirm failed", "error", err, "component", "fleet")
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "confirm failed")
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(out.Body()))
}

func (h *Handler) FetchBootstrapRSC(w http.ResponseWriter, r *http.Request) {
	token := chi.URLParam(r, "token")
	if token == "" {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "token required")
		return
	}
	body, filename, err := h.svc.FetchBootstrapRSC(r.Context(), token)
	if err != nil {
		switch {
		case errors.Is(err, ErrNotFound):
			httpx.WriteError(w, http.StatusNotFound, "BOOTSTRAP_NOT_FOUND", "Link expired, revoked, or invalid")
		case errors.Is(err, ErrConflict):
			httpx.WriteError(w, http.StatusGone, "BOOTSTRAP_EXHAUSTED", "Download limit reached; regenerate in admin")
		default:
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "fetch failed")
		}
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(body))
}

func (h *Handler) Bootstrap(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "routerId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid router id")
		return
	}
	// RadiusOverWG defaults true in the render when the router has a tunnel address.
	opts := BootstrapOptions{Mode: BootstrapModeFull}
	// Query overrides
	if m := r.URL.Query().Get("mode"); m != "" {
		opts.Mode = BootstrapMode(m)
	}
	if r.URL.Query().Get("rotate") == "true" || r.URL.Query().Get("rotate") == "1" {
		opts.Rotate = true
	}
	if v := r.URL.Query().Get("radius_over_wg"); v == "true" || v == "1" {
		opts.RadiusOverWG = true
	}
	// Optional JSON body (ignore empty body)
	if r.ContentLength != 0 {
		var body struct {
			Mode            string   `json:"mode"`
			Rotate          bool     `json:"rotate"`
			RadiusOverWG    *bool    `json:"radius_over_wg"`
			WANInterface    string   `json:"wan_interface"`
			HotspotDNSName  string   `json:"hotspot_dns_name"`
			HSGatewayCIDR   string   `json:"hs_gateway_cidr"`
			HSPoolRanges    string   `json:"hs_pool_ranges"`
			BridgePorts     []string `json:"bridge_ports"`
			CompleteSiteKit bool     `json:"complete_site_kit"`
			WifiEnabled     bool     `json:"wifi_enabled"`
			WifiSSID        string   `json:"wifi_ssid"`
			WifiIface       string   `json:"wifi_iface"`
		}
		if err := httpx.DecodeJSON(r, &body); err == nil {
			if body.Mode != "" {
				opts.Mode = BootstrapMode(body.Mode)
			}
			if body.Rotate {
				opts.Rotate = true
			}
			if body.RadiusOverWG != nil {
				opts.RadiusOverWG = *body.RadiusOverWG
			}
			opts.WANInterface = body.WANInterface
			opts.HotspotDNSName = body.HotspotDNSName
			opts.HSGatewayCIDR = body.HSGatewayCIDR
			opts.HSPoolRanges = body.HSPoolRanges
			opts.BridgePorts = body.BridgePorts
			opts.CompleteSiteKit = body.CompleteSiteKit
			opts.WifiEnabled = body.WifiEnabled
			opts.WifiSSID = body.WifiSSID
			opts.WifiIface = body.WifiIface
		}
	}
	out, err := h.svc.Bootstrap(r.Context(), c.OrgID, id, c.UserID, c.Role, opts)
	if err != nil {
		writeFleetErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// PatchRouter handles PATCH /v1/routers/{routerId}.
func (h *Handler) PatchRouter(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "routerId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid router id")
		return
	}
	var req PatchRouterRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid json")
		return
	}
	rt, err := h.svc.PatchRouter(r.Context(), c.OrgID, id, c.UserID, c.Role, req)
	if err != nil {
		writeFleetErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, rt)
}

// GetSetupState handles GET /v1/routers/{routerId}/setup-state.
func (h *Handler) GetSetupState(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "routerId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid router id")
		return
	}
	out, err := h.svc.GetSetupState(r.Context(), c.OrgID, id)
	if err != nil {
		writeFleetErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// ListInterfaces handles GET /v1/routers/{routerId}/interfaces.
func (h *Handler) ListInterfaces(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "routerId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid router id")
		return
	}
	out, err := h.svc.ListInterfaces(r.Context(), c.OrgID, id, c.Role)
	if err != nil {
		writeFleetErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// ApplyNetworkConfig is retired. The independent Phase-B plan produced
// incomplete portal configuration; all writes now use the Stage 2 orchestrator.
func (h *Handler) ApplyNetworkConfig(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "routerId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid router id")
		return
	}
	_ = c
	httpx.WriteJSON(w, http.StatusGone, map[string]any{
		"error": map[string]string{
			"code":    "NETWORK_CONFIG_RETIRED",
			"message": "Use POST /v1/routers/" + id.String() + "/configuration/apply (Stage 2) instead",
		},
	})
}

// GetConfigJob handles GET /v1/routers/{routerId}/network-config/jobs/{jobId}.
func (h *Handler) GetConfigJob(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	rid, err := uuid.Parse(chi.URLParam(r, "routerId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid router id")
		return
	}
	jid, err := uuid.Parse(chi.URLParam(r, "jobId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid job id")
		return
	}
	job, err := h.svc.GetConfigJob(r.Context(), c.OrgID, rid, jid)
	if err != nil {
		writeFleetErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, job)
}

// FetchNetworkConfigRSC handles GET /v1/network-config/{token}/rsc (public).
func (h *Handler) FetchNetworkConfigRSC(w http.ResponseWriter, r *http.Request) {
	token := chi.URLParam(r, "token")
	if token == "" {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "token required")
		return
	}
	body, filename, err := h.svc.FetchNetworkConfigRSC(r.Context(), token)
	if err != nil {
		switch {
		case errors.Is(err, ErrNotFound):
			httpx.WriteError(w, http.StatusNotFound, "NETWORK_CONFIG_NOT_FOUND", "Link expired or invalid")
		default:
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "fetch failed")
		}
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(body))
}

// GetRouterStatus handles GET /v1/routers/{routerId}/status.
func (h *Handler) GetRouterStatus(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "routerId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid router id")
		return
	}
	st, err := h.svc.GetRouterStatus(r.Context(), c.OrgID, id)
	if err != nil {
		writeFleetErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, st)
}

// ReportTelemetry handles POST /v1/routers/{routerId}/telemetry.
func (h *Handler) ReportTelemetry(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "routerId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid router id")
		return
	}
	var req TelemetryInput
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid json")
		return
	}
	st, err := h.svc.ReportTelemetry(r.Context(), c.OrgID, id, c.Role, req)
	if err != nil {
		writeFleetErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, st)
}

// MetricsEnableScript GET/POST /v1/routers/{routerId}/metrics-enable-rsc —
// short script to enable live metrics. With ?apply=true (or POST {"apply":true})
// the scheduler ops are pushed over WG and {applied, report} returned; the
// fallback RSC stays in the response either way (backward-compatible shape).
func (h *Handler) MetricsEnableScript(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "routerId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid router id")
		return
	}
	body, err := h.svc.MetricsEnableRSC(r.Context(), c.OrgID, id, c.Role)
	if err != nil {
		writeFleetErr(w, err)
		return
	}
	resp := map[string]any{
		"router_id": id,
		"rsc":       body,
		"guidance": []string{
			"Paste this into MikroTik New Terminal (requires Winbox/SSH access).",
			"Creates syntropy-edge API user + 30s telemetry scheduler.",
			"Dashboard CPU/memory should fill within ~30 seconds.",
		},
	}
	if applyRequested(r) {
		var push PushOutcome
		ops, opsErr := h.svc.MetricsEnableOps(r.Context(), id)
		if opsErr != nil {
			push.Reason = "could not build telemetry ops: " + opsErr.Error()
		} else if out, perr := h.svc.PushRouterOps(r.Context(), c.OrgID, id, c.Role, ops); perr != nil {
			writeFleetErr(w, perr)
			return
		} else {
			push = out
		}
		resp["applied"] = push.Applied
		resp["attempted"] = push.Attempted
		resp["report"] = push.Results
		if push.Reason != "" {
			resp["reason"] = push.Reason
		}
	}
	httpx.WriteJSON(w, http.StatusOK, resp)
}

// TetherEnableScript GET/POST /v1/routers/{routerId}/tether-enable-rsc — block
// Personal Hotspot without rebootstrap. With ?apply=true the ops are pushed over WG.
func (h *Handler) TetherEnableScript(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "routerId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid router id")
		return
	}
	body, err := h.svc.TetherEnableRSC(r.Context(), c.OrgID, id)
	if err != nil {
		writeFleetErr(w, err)
		return
	}
	resp := map[string]any{
		"router_id": id,
		"rsc":       body,
		"guidance": []string{
			"Paste this into MikroTik New Terminal (Winbox over WireGuard).",
			"Sets TTL=1 toward clients and drops tethered hops.",
			"Does not recreate the hotspot — current sessions stay online.",
			"A phone that already shared its hotspot will lose the second device immediately.",
		},
	}
	if applyRequested(r) {
		push, perr := h.svc.PushRouterOps(r.Context(), c.OrgID, id, c.Role, TetherEnableOps())
		if perr != nil {
			writeFleetErr(w, perr)
			return
		}
		resp["applied"] = push.Applied
		resp["attempted"] = push.Attempted
		resp["report"] = push.Results
		if push.Reason != "" {
			resp["reason"] = push.Reason
		}
	}
	httpx.WriteJSON(w, http.StatusOK, resp)
}

// RebootScript GET/POST /v1/routers/{routerId}/reboot-rsc. With ?apply=true
// the reboot op is pushed over WG (safe: tunnel re-establishes post-reboot).
func (h *Handler) RebootScript(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "routerId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid router id")
		return
	}
	body, err := h.svc.RebootRSC(r.Context(), c.OrgID, id)
	if err != nil {
		writeFleetErr(w, err)
		return
	}
	resp := map[string]any{
		"router_id": id,
		"rsc":       body,
		"guidance": []string{
			"Paste this into MikroTik New Terminal (Winbox over WireGuard).",
			"The router will drop the tunnel for about a minute, then reconnect.",
			"Does not factory-reset or change Hotspot configuration.",
		},
	}
	if applyRequested(r) {
		push, perr := h.svc.PushRouterOps(r.Context(), c.OrgID, id, c.Role, RebootOps())
		if perr != nil {
			writeFleetErr(w, perr)
			return
		}
		resp["applied"] = push.Applied
		resp["attempted"] = push.Attempted
		resp["report"] = push.Results
		if push.Reason != "" {
			resp["reason"] = push.Reason
		}
	}
	httpx.WriteJSON(w, http.StatusOK, resp)
}

// HardeningPackScript GET/POST /v1/routers/{routerId}/hardening-rsc — closes
// audit findings F2/F3 on pre-v10 routers. With ?apply=true the ops are pushed
// over WG (additive, idempotent).
func (h *Handler) HardeningPackScript(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "routerId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid router id")
		return
	}
	body, err := h.svc.HardeningPackRSC(r.Context(), c.OrgID, id)
	if err != nil {
		writeFleetErr(w, err)
		return
	}
	resp := map[string]any{
		"router_id": id,
		"rsc":       body,
		"guidance": []string{
			"Apply to every router (the auto-push does this once the tunnel is Online).",
			"Adds the terminal input drop, guest→WireGuard block, side-channel hardening,",
			"service source restriction, guest hygiene, and disables the factory admin",
			"once the named admin credential exists. Paste from WG terminal or local console.",
			"Idempotent. Push fails safely when the tunnel is down.",
		},
	}
	if applyRequested(r) {
		ops, oerr := h.svc.HardeningPackOpsFor(r.Context(), c.OrgID, id)
		if oerr != nil {
			writeFleetErr(w, oerr)
			return
		}
		push, perr := h.svc.PushRouterOps(r.Context(), c.OrgID, id, c.Role, ops)
		if perr != nil {
			writeFleetErr(w, perr)
			return
		}
		resp["applied"] = push.Applied
		resp["attempted"] = push.Attempted
		resp["report"] = push.Results
		if push.Reason != "" {
			resp["reason"] = push.Reason
		}
		// RB-08: the guarded factory-admin disable needs the named-admin
		// credential (the edge push user lacks the password policy) — run as
		// its own authenticated batch when the pack applied.
		if push.Applied {
			guarded, gerr := h.svc.PushGuardedAdminDisable(r.Context(), c.OrgID, id)
			if gerr == nil {
				resp["admin_disable"] = map[string]any{
					"attempted": guarded.Attempted,
					"applied":   guarded.Applied,
					"reason":    guarded.Reason,
				}
			}
		}
	}
	httpx.WriteJSON(w, http.StatusOK, resp)
}

// RegisterDevice handles POST /v1/routers/{routerId}/devices (HP-17).
func (h *Handler) RegisterDevice(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "routerId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid router id")
		return
	}
	var req RegisterDeviceRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 8<<10)).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid JSON body")
		return
	}
	out, err := h.svc.RegisterDevice(r.Context(), c.OrgID, id, c.UserID, c.Role, req)
	if err != nil {
		writeFleetErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, out)
}

// ListDevices handles GET /v1/routers/{routerId}/devices.
func (h *Handler) ListDevices(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "routerId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid router id")
		return
	}
	out, err := h.svc.ListDevices(r.Context(), c.OrgID, id)
	if err != nil {
		writeFleetErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"devices": out})
}

// ListOnlineDevices handles GET /v1/routers/{routerId}/online-devices.
func (h *Handler) ListOnlineDevices(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "routerId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid router id")
		return
	}
	out, err := h.svc.ListOnlineDevices(r.Context(), c.OrgID, id)
	if err != nil {
		writeFleetErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"devices": out})
}

// ListAccessPoints handles GET /v1/routers/{routerId}/access-points.
func (h *Handler) ListAccessPoints(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "routerId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid router id")
		return
	}
	out, err := h.svc.ListAccessPoints(r.Context(), c.OrgID, id)
	if err != nil {
		writeFleetErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"access_points": out})
}

// AddAccessPoint handles POST /v1/routers/{routerId}/access-points.
func (h *Handler) AddAccessPoint(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "routerId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid router id")
		return
	}
	var req AddAccessPointRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<10)).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid JSON body")
		return
	}
	ap, push, err := h.svc.AddAccessPoint(r.Context(), c.OrgID, id, c.Role, req)
	if err != nil {
		writeFleetErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{
		"access_point": ap,
		"applied":      push.Applied,
		"attempted":    push.Attempted,
		"reason":       push.Reason,
	})
}

// InstallAccessPoint handles POST /v1/routers/{routerId}/access-points/{apId}/install.
func (h *Handler) InstallAccessPoint(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	routerID, err := uuid.Parse(chi.URLParam(r, "routerId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid router id")
		return
	}
	apID, err := uuid.Parse(chi.URLParam(r, "apId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid access point id")
		return
	}
	ap, push, err := h.svc.InstallAccessPoint(r.Context(), c.OrgID, routerID, apID, c.Role)
	if err != nil {
		writeFleetErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"access_point": ap,
		"applied":      push.Applied,
		"attempted":    push.Attempted,
		"reason":       push.Reason,
	})
}

// ClearAccessPointBypass handles POST /v1/routers/{routerId}/access-points/{apId}/clear-bypass.
func (h *Handler) ClearAccessPointBypass(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	routerID, err := uuid.Parse(chi.URLParam(r, "routerId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid router id")
		return
	}
	apID, err := uuid.Parse(chi.URLParam(r, "apId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid access point id")
		return
	}
	ap, push, err := h.svc.ClearAccessPointBypass(r.Context(), c.OrgID, routerID, apID, c.Role)
	if err != nil {
		writeFleetErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"access_point": ap,
		"applied":      push.Applied,
		"attempted":    push.Attempted,
		"reason":       push.Reason,
	})
}

// RemoveAccessPoint handles DELETE /v1/routers/{routerId}/access-points/{apId}.
func (h *Handler) RemoveAccessPoint(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	routerID, err := uuid.Parse(chi.URLParam(r, "routerId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid router id")
		return
	}
	apID, err := uuid.Parse(chi.URLParam(r, "apId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid access point id")
		return
	}
	push, err := h.svc.RemoveAccessPoint(r.Context(), c.OrgID, routerID, apID, c.Role)
	if err != nil {
		writeFleetErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"removed": true, "applied": push.Applied})
}

// RevokeDevice handles DELETE /v1/devices/{deviceId}.
func (h *Handler) RevokeDevice(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "deviceId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid device id")
		return
	}
	if err := h.svc.RevokeDevice(r.Context(), c.OrgID, id, c.UserID, c.Role); err != nil {
		writeFleetErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"revoked": true})
}

// applyRequested reports whether the caller asked for a live op push:
// ?apply=true on GET or {"apply":true} body on POST.
func applyRequested(r *http.Request) bool {
	if strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("apply")), "true") {
		return true
	}
	if r.Method == http.MethodPost {
		var b struct {
			Apply bool `json:"apply"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 4<<10)).Decode(&b); err == nil {
			return b.Apply
		}
	}
	return false
}

// DeleteRouter handles DELETE /v1/routers/{routerId}.
func (h *Handler) DeleteRouter(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "routerId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid router id")
		return
	}
	if err := h.svc.DeleteRouter(r.Context(), c.OrgID, id, c.UserID, c.Role); err != nil {
		writeFleetErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// telemetryStr bounds a free-text telemetry query param: printable, no control
// characters, max 64 chars — it is attacker-writable (unauthenticated endpoint).
func telemetryStr(v string) string {
	v = strings.TrimSpace(v)
	if len(v) > 64 {
		v = v[:64]
	}
	var b strings.Builder
	for _, r := range v {
		if r >= 0x20 && r < 0x7F {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// EdgeTelemetry handles GET/POST /v1/edge/telemetry/{token} from MikroTik scheduler (no JWT).
func (h *Handler) EdgeTelemetry(w http.ResponseWriter, r *http.Request) {
	token := chi.URLParam(r, "token")
	var in TelemetryInput
	if r.Method == http.MethodPost && r.ContentLength != 0 {
		_ = httpx.DecodeJSON(r, &in)
	}
	// Query form from RouterOS /tool fetch: ?cpu=12&mem=40
	if v := r.URL.Query().Get("cpu"); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			in.CPULoadPct = &f
		}
	}
	if v := r.URL.Query().Get("mem"); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			in.MemoryUsedPct = &f
		}
	}
	if v := r.URL.Query().Get("temp"); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			in.TemperatureC = &f
		}
	}
	if v := r.URL.Query().Get("disk"); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			in.DiskUsedPct = &f
		}
	}
	// RB-13: RouterOS identity for the lifecycle view (version staleness).
	if v := telemetryStr(r.URL.Query().Get("ver")); v != "" {
		in.OSVersion = &v
	}
	if v := telemetryStr(r.URL.Query().Get("board")); v != "" {
		in.BoardName = &v
	}
	if v := telemetryStr(r.URL.Query().Get("fw")); v != "" {
		in.Firmware = &v
	}
	// EN-16: provisioning stage beacon (advance-only hub-side).
	if v := telemetryStr(r.URL.Query().Get("stage")); v != "" {
		in.Stage = &v
	}
	online := true
	in.Online = &online
	st, err := h.svc.ReportEdgeTelemetry(r.Context(), token, in)
	if err != nil {
		writeFleetErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true, "router_id": st.RouterID})
}

// GetSite handles GET /v1/sites/{siteId}.
func (h *Handler) GetSite(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "siteId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid site id")
		return
	}
	site, err := h.svc.GetSite(r.Context(), c.OrgID, id)
	if err != nil {
		writeFleetErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, site)
}

// PutSiteBranding handles PUT /v1/sites/{siteId}/branding.
func (h *Handler) PutSiteBranding(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "siteId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid site id")
		return
	}
	var raw map[string]any
	if err := httpx.DecodeJSON(r, &raw); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid json")
		return
	}
	// Accept either the branding object itself or { "branding": {...} }
	payload := any(raw)
	if inner, ok := raw["branding"]; ok {
		payload = inner
	}
	body, err := json.Marshal(payload)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid branding payload")
		return
	}
	site, err := h.svc.PutSiteBranding(r.Context(), c.OrgID, id, c.Role, body)
	if err != nil {
		writeFleetErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, site)
}

// PutSiteMedia POST /v1/sites/{siteId}/media/{kind}
func (h *Handler) PutSiteMedia(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "siteId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid site id")
		return
	}
	kind := chi.URLParam(r, "kind")
	if err := r.ParseMultipartForm(maxBannerBytes + 64*1024); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "multipart file required")
		return
	}
	f, hdr, err := r.FormFile("file")
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "file field required")
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxBannerBytes+1))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "could not read file")
		return
	}
	ct := hdr.Header.Get("Content-Type")
	if ct == "" || ct == "application/octet-stream" {
		ct = hdr.Filename
		switch {
		case strings.HasSuffix(strings.ToLower(ct), ".png"):
			ct = "image/png"
		case strings.HasSuffix(strings.ToLower(ct), ".jpg"), strings.HasSuffix(strings.ToLower(ct), ".jpeg"):
			ct = "image/jpeg"
		case strings.HasSuffix(strings.ToLower(ct), ".webp"):
			ct = "image/webp"
		default:
			ct = hdr.Header.Get("Content-Type")
		}
	}
	url, err := h.svc.PutSiteMedia(r.Context(), c.OrgID, id, c.Role, kind, ct, data)
	if err != nil {
		writeFleetErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"url": url, "kind": kind})
}

// GetPublicSiteMedia GET /v1/public/sites/{siteId}/media/{kind}
func (h *Handler) GetPublicSiteMedia(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "siteId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid site id")
		return
	}
	kind := chi.URLParam(r, "kind")
	ct, data, err := h.svc.GetPublicSiteMedia(r.Context(), id, kind)
	if err != nil {
		writeFleetErr(w, err)
		return
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func writeFleetErr(w http.ResponseWriter, err error) {
	if platformbilling.WriteHTTP(w, err) {
		return
	}
	if writeStage2Validation(w, err) {
		return
	}
	switch {
	case errors.Is(err, ErrBootstrapFrozen):
		httpx.WriteError(w, http.StatusConflict, "BOOTSTRAP_FROZEN", "Bootstrap is frozen for this router")
	case errors.Is(err, ErrForbidden):
		httpx.WriteError(w, http.StatusForbidden, "AUTH_FORBIDDEN", "Insufficient role")
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "FLEET_NOT_FOUND", "Not found")
	case errors.Is(err, ErrConflict):
		httpx.WriteError(w, http.StatusConflict, "FLEET_CONFLICT", err.Error())
	case errors.Is(err, ErrInvalidInput):
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", err.Error())
	case errors.Is(err, ErrEdgeNotReady):
		httpx.WriteError(w, http.StatusConflict, "EDGE_NOT_READY", "Organization edge not ready — finish Get started provisioning first")
	default:
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Fleet operation failed")
	}
}

// ListBootstrapArtifacts handles GET /v1/routers/{routerId}/bootstrap-artifacts.
// Metadata only — script bodies never leave via this route (EN-18).
func (h *Handler) ListBootstrapArtifacts(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "routerId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid router id")
		return
	}
	arts, err := h.svc.ListBootstrapArtifacts(r.Context(), c.OrgID, id)
	if err != nil {
		writeFleetErr(w, err)
		return
	}
	if arts == nil {
		arts = []BootstrapArtifactRow{}
	}
	httpx.WriteJSON(w, http.StatusOK, arts)
}

var revealAdminRL = ratelimit.New(5, 10*time.Minute)

// RevealRouterAdmin handles POST /v1/routers/{routerId}/admin-credentials/reveal.
// Owner-only, org-scoped (404 cross-org), audited, rate-limited per user.
func (h *Handler) RevealRouterAdmin(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "routerId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid router id")
		return
	}
	if !revealAdminRL.Allow("router-admin:" + c.UserID.String()) {
		httpx.WriteError(w, http.StatusTooManyRequests, "RATE_LIMITED", "Too many requests")
		return
	}
	u, p, err := h.svc.RevealRouterAdminCredential(r.Context(), c.OrgID, id, c.UserID, c.Role)
	if errors.Is(err, ErrRouterAdminUnavailable) {
		httpx.WriteError(w, http.StatusConflict, "ROUTER_ADMIN_UNAVAILABLE", "No router admin credential is stored yet; bootstrap the router first")
		return
	}
	if err != nil {
		writeFleetErr(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"username": u, "password": p})
}

var installAdminRL = ratelimit.New(5, 10*time.Minute)

// InstallRouterAdmin handles POST /v1/routers/{routerId}/admin-credentials/install.
// Owner-only. Pushes the stored named admin over the tunnel and then disables
// the factory admin. The password is not returned.
func (h *Handler) InstallRouterAdmin(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "routerId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid router id")
		return
	}
	if !installAdminRL.Allow("router-admin-install:" + c.UserID.String()) {
		httpx.WriteError(w, http.StatusTooManyRequests, "RATE_LIMITED", "Too many requests")
		return
	}
	user, installed, disabled, reason, err := h.svc.InstallRouterAdmin(r.Context(), c.OrgID, id, c.UserID, c.Role)
	if errors.Is(err, ErrRouterAdminUnavailable) {
		httpx.WriteError(w, http.StatusConflict, "ROUTER_ADMIN_UNAVAILABLE", "No router admin credential is stored yet; bootstrap the router first")
		return
	}
	if err != nil {
		writeFleetErr(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"username":               user,
		"installed":              installed,
		"factory_admin_disabled": disabled,
		"reason":                 reason,
	})
}
