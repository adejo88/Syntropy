package fleet

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/auth"
)

// Stage2WizardView is GET /v1/routers/{id}/stage2.
type Stage2ApplyInfo struct {
	ID             string     `json:"id"`
	SpecVersion    int64      `json:"spec_version"`
	SpecHash       string     `json:"spec_hash"`
	Status         string     `json:"status"`
	CurrentStep    int        `json:"current_step"`
	Attempt        int        `json:"attempt"`
	LastErrorClass string     `json:"last_error_class,omitempty"`
	LastError      string     `json:"last_error,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	FinishedAt     *time.Time `json:"finished_at,omitempty"`
}

type Stage2WizardView struct {
	WizardReady         bool              `json:"wizard_ready"`
	WizardBlockedReason string            `json:"wizard_blocked_reason,omitempty"`
	ProvisionStatus     string            `json:"provision_status"`
	Stage2Cursor        int               `json:"stage2_cursor"`
	StageDetail         string            `json:"stage_detail,omitempty"`
	Online              bool              `json:"online"`
	BoardName           *string           `json:"board_name,omitempty"`
	OSVersion           *string           `json:"os_version,omitempty"`
	Wireless            bool              `json:"wireless"`
	Inventory           []RouterInterface `json:"inventory"`
	InventorySource     string            `json:"inventory_source,omitempty"`
	InventoryAt         *time.Time        `json:"inventory_at,omitempty"`
	Spec                Stage2Spec        `json:"spec"`
	Defaults            Stage2Spec        `json:"defaults"`
	Applied             *Stage2Spec       `json:"applied,omitempty"`
	Diff                []Stage2DiffLine  `json:"diff,omitempty"`
	Issues              []Stage2Issue     `json:"issues,omitempty"`
	Warnings            []string          `json:"warnings,omitempty"`
	CanApply            bool              `json:"can_apply"`
	CanApplyDryRun      bool              `json:"can_apply_dry_run"`
	LastApply           *Stage2ApplyInfo  `json:"last_apply,omitempty"`
	Health              *RouterHealth     `json:"health,omitempty"`
	Day2                bool              `json:"day2"`
	Sites               []SiteBrief       `json:"sites,omitempty"`
	SiteName            string            `json:"site_name,omitempty"`
	SiteTimezone        string            `json:"site_timezone,omitempty"`
}

// SiteBrief is a compact site row for the identity step.
type SiteBrief struct {
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	Timezone string    `json:"timezone"`
}

// Stage2Preview is POST /v1/routers/{id}/stage2/preview.
type Stage2Preview struct {
	Spec     Stage2Spec       `json:"spec"`
	Diff     []Stage2DiffLine `json:"diff"`
	Plan     Stage2PlanMeta   `json:"plan"`
	Issues   []Stage2Issue    `json:"issues"`
	Valid    bool             `json:"valid"`
	Day2     bool             `json:"day2"`
	Warnings []string         `json:"warnings,omitempty"`
}

// Stage2ApplyResult is the response to POST .../stage2/apply.
type Stage2ApplyResult struct {
	DryRun          bool             `json:"dry_run"`
	Queued          bool             `json:"queued"`
	ApplyID         string           `json:"apply_id,omitempty"`
	ProvisionStatus string           `json:"provision_status"`
	Plan            Stage2PlanMeta   `json:"plan"`
	Diff            []Stage2DiffLine `json:"diff,omitempty"`
	Issues          []Stage2Issue    `json:"issues,omitempty"`
	Message         string           `json:"message"`
}

type stage2Row struct {
	status     string
	cursor     int
	detail     string
	raw        []byte
	appliedRaw []byte
	tun        *string
	board      *string
	osver      *string
	ifaces     []byte
	ifacesAt   *time.Time
	siteID     uuid.UUID
	siteName   string
	siteTZ     string
}

func (s *Service) loadStage2Row(ctx context.Context, orgID, routerID uuid.UUID) (stage2Row, error) {
	var row stage2Row
	err := s.pool.QueryRow(ctx, `
		SELECT COALESCE(r.provision_status, ''), r.stage2_cursor,
			COALESCE(r.stage_detail, ''),
			COALESCE(r.stage2_spec, 'null'::jsonb),
			COALESCE(r.stage2_spec_applied, 'null'::jsonb),
			r.wg_allowed_ip::text,
			r.board_name, r.os_version,
			COALESCE(r.last_interfaces, '[]'::jsonb),
			r.last_interfaces_at,
			r.site_id, COALESCE(si.name, ''), COALESCE(si.timezone, '')
		FROM routers r
		JOIN sites si ON si.id = r.site_id
		WHERE r.id = $1 AND r.org_id = $2
	`, routerID, orgID).Scan(
		&row.status, &row.cursor, &row.detail, &row.raw, &row.appliedRaw,
		&row.tun, &row.board, &row.osver, &row.ifaces, &row.ifacesAt,
		&row.siteID, &row.siteName, &row.siteTZ,
	)
	return row, err
}

func parseSpec(raw []byte) (Stage2Spec, bool) {
	var spec Stage2Spec
	if len(raw) == 0 || string(raw) == "null" {
		return spec, false
	}
	if err := json.Unmarshal(raw, &spec); err != nil {
		return spec, false
	}
	spec.Normalize()
	return spec, true
}

func (s *Service) storedWANPassword(ctx context.Context, orgID, routerID uuid.UUID) string {
	var raw []byte
	err := s.pool.QueryRow(ctx, `
		SELECT COALESCE(stage2_spec, 'null'::jsonb) FROM routers WHERE id = $1 AND org_id = $2
	`, routerID, orgID).Scan(&raw)
	if err != nil {
		return ""
	}
	spec, ok := parseSpec(raw)
	if !ok {
		return ""
	}
	return spec.WANPPPoEPass
}

func parseInventory(raw []byte) []RouterInterface {
	var items []RouterInterface
	if len(raw) == 0 || string(raw) == "null" {
		return items
	}
	_ = json.Unmarshal(raw, &items)
	return items
}

func (s *Service) orgUsedCIDRs(ctx context.Context, orgID, except uuid.UUID) ([]string, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT COALESCE(stage2_spec, 'null'::jsonb),
			COALESCE(stage2_spec_applied, 'null'::jsonb),
			wg_allowed_ip::text
		FROM routers WHERE org_id = $1 AND id <> $2
	`, orgID, except)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var used []string
	for rows.Next() {
		var raw, applied []byte
		var tun *string
		if err := rows.Scan(&raw, &applied, &tun); err != nil {
			continue
		}
		if spec, ok := parseSpec(raw); ok {
			used = append(used, CollectSpecCIDRs(spec)...)
		}
		if spec, ok := parseSpec(applied); ok {
			used = append(used, CollectSpecCIDRs(spec)...)
		}
		if tun != nil && strings.TrimSpace(*tun) != "" {
			used = append(used, *tun)
		}
	}
	return used, rows.Err()
}

func (s *Service) listSiteBriefs(ctx context.Context, orgID uuid.UUID) ([]SiteBrief, error) {
	sites, err := s.ListSites(ctx, orgID)
	if err != nil {
		return nil, err
	}
	out := make([]SiteBrief, 0, len(sites))
	for _, si := range sites {
		out = append(out, SiteBrief{ID: si.ID, Name: si.Name, Timezone: si.Timezone})
	}
	return out, nil
}

// GetStage2Wizard returns inventory, defaults, current spec and apply-readiness.
func (s *Service) GetStage2Wizard(ctx context.Context, orgID, routerID uuid.UUID) (Stage2WizardView, error) {
	r, err := s.GetRouter(ctx, orgID, routerID)
	if err != nil {
		return Stage2WizardView{}, err
	}
	st, err := s.GetRouterStatus(ctx, orgID, routerID)
	if err != nil {
		return Stage2WizardView{}, err
	}
	row, err := s.loadStage2Row(ctx, orgID, routerID)
	if err != nil {
		return Stage2WizardView{}, err
	}
	inv := parseInventory(row.ifaces)
	used, err := s.orgUsedCIDRs(ctx, orgID, routerID)
	if err != nil {
		return Stage2WizardView{}, err
	}
	if row.tun != nil && *row.tun != "" {
		used = append(used, *row.tun)
	}
	defs := DefaultStage2Spec(Stage2DefaultsInput{
		RouterName:    r.Name,
		NasIdentifier: r.NasIdentifier,
		SiteID:        r.SiteID.String(),
		SiteName:      row.siteName,
		SiteTimezone:  row.siteTZ,
		PortalSlug:    r.PortalSlug,
		PortalHost:    s.portalHost,
		WANInterface:  firstNonEmpty(r.WANInterface, ""),
		MgmtPort:      "",
		Inventory:     inv,
		UsedCIDRs:     used,
		HasWireless:   inventoryHasWireless(inv),
	})
	spec, ok := parseSpec(row.raw)
	if !ok {
		spec = defs
	} else {
		// Fill any missing service slots (e.g. a v1 spec) from defaults
		// so the UI can offer PPPoE/IPoE without inventing CIDRs.
		spec = mergeDefaults(spec, defs)
	}
	if spec.WANInterface == "" {
		spec.WANInterface = r.WANInterface
	}
	if spec.NasIdentifier == "" {
		spec.NasIdentifier = r.NasIdentifier
	}
	if spec.DisplayName == "" {
		spec.DisplayName = r.Name
	}
	if spec.SiteID == "" {
		spec.SiteID = r.SiteID.String()
	}
	spec.Normalize()

	var applied *Stage2Spec
	if ap, ok := parseSpec(row.appliedRaw); ok {
		ap = ap.RedactSecrets()
		applied = &ap
	}

	issues := ValidateStage2Spec(spec, Stage2ValidateInput{
		Inventory:       inv,
		UsedCIDRs:       used,
		TunnelCIDR:      deref(row.tun),
		ProvisionStatus: row.status,
		HasApplied:      applied != nil,
		Applied:         derefSpec(applied),
	})
	sites, _ := s.listSiteBriefs(ctx, orgID)

	view := Stage2WizardView{
		ProvisionStatus: row.status,
		Stage2Cursor:    row.cursor,
		StageDetail:     row.detail,
		Online:          st.Online,
		BoardName:       row.board,
		OSVersion:       row.osver,
		Wireless:        inventoryHasWireless(inv),
		Inventory:       inv,
		InventoryAt:     row.ifacesAt,
		Spec:            spec.RedactSecrets(),
		Defaults:        defs.RedactSecrets(),
		Applied:         applied,
		Issues:          issues,
		CanApplyDryRun:  len(inv) > 0,
		Day2:            row.status == ProvisionStatusReady && applied != nil,
		Sites:           sites,
		SiteName:        row.siteName,
		SiteTimezone:    row.siteTZ,
	}
	if applied != nil {
		view.Diff = DiffStage2Spec(*applied, spec)
	}
	if len(inv) == 0 {
		view.WizardReady = false
		view.WizardBlockedReason = "Paste the Connect command. This form opens after the router enrolls and reports its interfaces."
	} else {
		view.WizardReady = true
		view.InventorySource = "enroll"
	}
	applyOK := view.WizardReady && !HasBlockingIssues(issues) &&
		(row.status == ProvisionStatusConnected || row.status == ProvisionStatusConfiguring ||
			row.status == ProvisionStatusFailed || row.status == ProvisionStatusReady)
	view.CanApply = applyOK && st.Online
	if view.CanApply && view.Day2 && len(view.Diff) == 0 {
		view.CanApply = false
	}
	for _, iss := range issues {
		if iss.Severity == "warning" {
			view.Warnings = append(view.Warnings, iss.Message)
		}
	}
	view.LastApply, _ = s.latestStage2Apply(ctx, orgID, routerID)
	view.Health, _ = s.getRouterHealth(ctx, orgID, routerID)
	if view.LastApply != nil && view.LastApply.Status == "configured_unverified" {
		view.CanApply = false
	}
	return view, nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func derefSpec(s *Stage2Spec) Stage2Spec {
	if s == nil {
		return Stage2Spec{}
	}
	return *s
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

func mergeDefaults(spec, defs Stage2Spec) Stage2Spec {
	have := map[string]bool{}
	for _, svc := range spec.Services {
		have[svc.Mode] = true
	}
	for _, d := range defs.Services {
		if !have[d.Mode] {
			// Disabled extra modes (PPPoE/IPoE) so the operator can turn them on.
			d.Enabled = d.Mode == ServiceModeHotspot && len(spec.Services) == 0
			spec.Services = append(spec.Services, d)
		}
	}
	if spec.Timezone == "" {
		spec.Timezone = defs.Timezone
	}
	if spec.NTPServers == "" {
		spec.NTPServers = defs.NTPServers
	}
	if spec.Wifi == nil && defs.Wifi != nil {
		spec.Wifi = defs.Wifi
	}
	spec.Normalize()
	return spec
}

// SaveStage2Spec validates and stores the desired-state document.
func (s *Service) SaveStage2Spec(ctx context.Context, orgID, routerID uuid.UUID, incoming Stage2Spec) (Stage2WizardView, error) {
	return s.saveStage2Spec(ctx, orgID, routerID, incoming, false)
}

// saveStage2Spec carries the apply-only WAN change confirmation.
func (s *Service) saveStage2Spec(ctx context.Context, orgID, routerID uuid.UUID, incoming Stage2Spec, confirmWANChange bool) (Stage2WizardView, error) {
	if bootstrapFrozen(routerID) {
		return Stage2WizardView{}, ErrBootstrapFrozen
	}
	view, err := s.GetStage2Wizard(ctx, orgID, routerID)
	if err != nil {
		return Stage2WizardView{}, err
	}
	if !view.WizardReady {
		return Stage2WizardView{}, fmt.Errorf("%w: %s", ErrInvalidInput, view.WizardBlockedReason)
	}
	if pw := s.storedWANPassword(ctx, orgID, routerID); pw != "" {
		view.Spec.WANPPPoEPass = pw
		view.Spec.WANPPPoESet = true
	}
	incoming = keepWANPassword(view.Spec, incoming)
	ApplyCompleteSiteKit(&incoming, view.Inventory)
	incoming.Normalize()

	used, err := s.orgUsedCIDRs(ctx, orgID, routerID)
	if err != nil {
		return Stage2WizardView{}, err
	}
	row, err := s.loadStage2Row(ctx, orgID, routerID)
	if err != nil {
		return Stage2WizardView{}, err
	}
	if row.tun != nil {
		used = append(used, *row.tun)
	}
	issues := ValidateStage2Spec(incoming, Stage2ValidateInput{
		Inventory:        view.Inventory,
		UsedCIDRs:        used,
		TunnelCIDR:       deref(row.tun),
		ProvisionStatus:  view.ProvisionStatus,
		HasApplied:       view.Applied != nil,
		Applied:          derefSpec(view.Applied),
		ConfirmWANChange: confirmWANChange,
	})
	if err := BlockingError(issues); err != nil {
		return Stage2WizardView{}, err
	}
	raw, err := json.Marshal(incoming)
	if err != nil {
		return Stage2WizardView{}, err
	}
	_, err = s.pool.Exec(ctx, `
		UPDATE routers SET stage2_spec = $3::jsonb,
			wan_interface = COALESCE(NULLIF($4, ''), wan_interface),
			updated_at = NOW()
		WHERE id = $1 AND org_id = $2
	`, routerID, orgID, raw, incoming.WANInterface)
	if err != nil {
		return Stage2WizardView{}, err
	}
	return s.GetStage2Wizard(ctx, orgID, routerID)
}

func keepWANPassword(stored, incoming Stage2Spec) Stage2Spec {
	pass := strings.TrimSpace(incoming.WANPPPoEPass)
	if pass == "" || pass == "********" || incoming.WANPPPoESet && pass == "" {
		incoming.WANPPPoEPass = stored.WANPPPoEPass
		// The stored copy in the view is redacted. Reload is handled by
		// the caller passing the redacted view — we must not wipe a
		// previously saved password. The Save path re-reads the raw spec
		// below when incoming is empty.
		incoming.WANPPPoESet = stored.WANPPPoESet || incoming.WANPPPoESet
	}
	return incoming
}

// PreviewStage2Spec validates a candidate (possibly unsaved) spec and
// returns the step plan plus a diff against the last applied spec.
func (s *Service) PreviewStage2Spec(ctx context.Context, orgID, routerID uuid.UUID, incoming *Stage2Spec) (Stage2Preview, error) {
	return s.previewStage2Spec(ctx, orgID, routerID, incoming, false)
}

// previewStage2Spec carries the apply-only WAN change confirmation; the
// preview endpoint always passes false.
func (s *Service) previewStage2Spec(ctx context.Context, orgID, routerID uuid.UUID, incoming *Stage2Spec, confirmWANChange bool) (Stage2Preview, error) {
	view, err := s.GetStage2Wizard(ctx, orgID, routerID)
	if err != nil {
		return Stage2Preview{}, err
	}
	if pw := s.storedWANPassword(ctx, orgID, routerID); pw != "" {
		view.Spec.WANPPPoEPass = pw
		view.Spec.WANPPPoESet = true
	}
	spec := view.Spec
	if incoming != nil {
		cand := keepWANPassword(view.Spec, *incoming)
		ApplyCompleteSiteKit(&cand, view.Inventory)
		cand.Normalize()
		spec = cand
	}
	row, err := s.loadStage2Row(ctx, orgID, routerID)
	if err != nil {
		return Stage2Preview{}, err
	}
	used, err := s.orgUsedCIDRs(ctx, orgID, routerID)
	if err != nil {
		return Stage2Preview{}, err
	}
	if row.tun != nil {
		used = append(used, *row.tun)
	}
	issues := ValidateStage2Spec(spec, Stage2ValidateInput{
		Inventory:        view.Inventory,
		UsedCIDRs:        used,
		TunnelCIDR:       deref(row.tun),
		ProvisionStatus:  view.ProvisionStatus,
		HasApplied:       view.Applied != nil,
		Applied:          derefSpec(view.Applied),
		ConfirmWANChange: confirmWANChange,
	})
	tunnelIP := deref(row.tun)
	// Secrets are not required for a preview of step names. Use placeholders
	// so RADIUS ops still appear in the plan (values are not returned).
	spec.APIHost = hostFromURL(s.apiBase)
	steps := Stage2Plan(spec, tunnelIP, s.hubWGAddress(), "0.0.0.0", 1812, 1813, "preview", "", "", "")
	out := Stage2Preview{
		Spec:   spec.RedactSecrets(),
		Plan:   PlanMeta(steps),
		Issues: issues,
		Valid:  !HasBlockingIssues(issues),
		Day2:   view.Day2,
	}
	if view.Applied != nil {
		out.Diff = DiffStage2Spec(*view.Applied, spec)
	} else {
		out.Diff = DiffStage2Spec(Stage2Spec{}, spec)
	}
	for _, iss := range issues {
		if iss.Severity == "warning" {
			out.Warnings = append(out.Warnings, iss.Message)
		}
	}
	return out, nil
}

// RequestStage2Apply saves (if a spec is posted), validates, and either
// dry-runs the plan or queues a real apply over the tunnel. confirmWANChange
// is the operator's explicit OK for a WAN interface or type change.
func (s *Service) RequestStage2Apply(ctx context.Context, orgID, routerID uuid.UUID, incoming *Stage2Spec, dryRun, confirmWANChange bool, role auth.Role) (Stage2ApplyResult, error) {
	if bootstrapFrozen(routerID) {
		return Stage2ApplyResult{}, ErrBootstrapFrozen
	}
	if incoming != nil {
		if _, err := s.saveStage2Spec(ctx, orgID, routerID, *incoming, confirmWANChange); err != nil {
			return Stage2ApplyResult{}, err
		}
	}
	prev, err := s.previewStage2Spec(ctx, orgID, routerID, nil, confirmWANChange)
	if err != nil {
		return Stage2ApplyResult{}, err
	}
	if !prev.Valid {
		return Stage2ApplyResult{}, BlockingError(prev.Issues)
	}
	view, err := s.GetStage2Wizard(ctx, orgID, routerID)
	if err != nil {
		return Stage2ApplyResult{}, err
	}

	if dryRun {
		return Stage2ApplyResult{
			DryRun:          true,
			Queued:          false,
			ProvisionStatus: view.ProvisionStatus,
			Plan:            prev.Plan,
			Diff:            prev.Diff,
			Issues:          prev.Issues,
			Message:         "Dry run — no changes were pushed to the router.",
		}, nil
	}

	if !view.CanApply {
		reason := "cannot apply Configuration yet"
		if !view.Online {
			reason = "the management tunnel must be online before apply"
		} else if view.ProvisionStatus == ProvisionStatusPendingPaste || view.ProvisionStatus == "" {
			reason = "wait until the portal shows Connected"
		} else if view.Day2 && len(prev.Diff) == 0 {
			reason = "no changes to apply"
		}
		return Stage2ApplyResult{}, fmt.Errorf("%w: %s", ErrInvalidInput, reason)
	}

	// Day-2 or a changed spec: restart the cursor so every step is re-verified.
	reset := view.Stage2Cursor
	if view.Day2 && len(prev.Diff) > 0 {
		reset = 0
	}
	if view.ProvisionStatus == ProvisionStatusFailed {
		// Resume from the last successful cursor unless the spec changed.
		if len(prev.Diff) > 0 {
			reset = 0
		}
	}
	if _, err := s.pool.Exec(ctx, `
		UPDATE routers SET stage2_cursor = $3,
			provision_status = $4,
			stage_detail = 'Configuration apply queued',
			stage_updated_at = NOW(), updated_at = NOW()
		WHERE id = $1 AND org_id = $2
	`, routerID, orgID, reset, ProvisionStatusConfiguring); err != nil {
		return Stage2ApplyResult{}, err
	}
	applyID, err := s.QueueStage2Apply(ctx, orgID, routerID)
	if err != nil {
		return Stage2ApplyResult{}, err
	}
	_ = role
	return Stage2ApplyResult{
		DryRun:          false,
		Queued:          true,
		ApplyID:         applyID.String(),
		ProvisionStatus: ProvisionStatusConfiguring,
		Plan:            prev.Plan,
		Diff:            prev.Diff,
		Issues:          prev.Issues,
		Message:         "Configuration queued. Watch this page for Ready. Failures are resumable from the last verified step.",
	}, nil
}
