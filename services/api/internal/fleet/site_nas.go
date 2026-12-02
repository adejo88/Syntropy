package fleet

import (
	"context"
	"encoding/json"
	"log/slog"

	"github.com/google/uuid"
)

// enqueueSiteNASRefresh asks the worker to rewrite the NAS-Identifier check of
// the site's live voucher grants (site-scoped roaming) after a router joined,
// left, or was disabled / re-enabled. Best effort: a missed refresh only
// narrows roaming until the next change, it never widens access.
func (s *Service) enqueueSiteNASRefresh(ctx context.Context, orgID, siteID uuid.UUID) {
	if s.pool == nil || siteID == uuid.Nil {
		return
	}
	payload, _ := json.Marshal(map[string]string{"site_id": siteID.String()})
	if _, err := s.pool.Exec(ctx, `
		INSERT INTO outbox (org_id, aggregate_type, aggregate_id, event_type, payload)
		VALUES ($1, 'site', $2, 'radius_site_nas_refresh', $3)
	`, orgID, siteID, payload); err != nil {
		slog.Warn("site NAS refresh enqueue failed", "org_id", orgID, "site_id", siteID, "error", err)
	}
}
