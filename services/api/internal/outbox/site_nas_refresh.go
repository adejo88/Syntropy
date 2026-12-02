package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/radiuswriter"
)

// EventSiteNASRefresh rewrites the NAS-Identifier check of a site's live
// voucher grants after its router set changed (site-scoped roaming).
const EventSiteNASRefresh = "radius_site_nas_refresh"

var errBadPayload = errors.New("bad payload")

func isBadPayload(err error) bool { return errors.Is(err, errBadPayload) }

// handleSiteNASRefresh only rewrites radcheck rows; it sends nothing to any
// router, so retries are harmless.
func (r *Runner) handleSiteNASRefresh(ctx context.Context, orgID uuid.UUID, payload json.RawMessage) error {
	var p struct {
		SiteID string `json:"site_id"`
	}
	if err := json.Unmarshal(payload, &p); err != nil {
		return errBadPayload
	}
	siteID, err := uuid.Parse(p.SiteID)
	if err != nil {
		return errBadPayload
	}
	n, err := radiuswriter.RefreshSiteNAS(ctx, r.pool, orgID, siteID)
	if err != nil {
		return err
	}
	slog.Info("site NAS check refreshed", "org_id", orgID, "site_id", siteID, "grants", n)
	return nil
}
