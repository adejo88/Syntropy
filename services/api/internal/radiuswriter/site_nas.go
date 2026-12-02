package radiuswriter

import (
	"context"
	"regexp"
	"sort"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// SiteNASCheck builds the radcheck NAS-Identifier row for a grant that may
// authenticate on any of the given NAS identifiers. One router keeps the exact
// `==` match; several become an anchored `=~` alternation of quoted names so
// no other NAS (another site, another org) can ever match.
func SiteNASCheck(nas []string) (op, value string, ok bool) {
	seen := map[string]bool{}
	var list []string
	for _, n := range nas {
		n = strings.TrimSpace(n)
		if n == "" || seen[n] {
			continue
		}
		seen[n] = true
		list = append(list, n)
	}
	switch len(list) {
	case 0:
		return "", "", false
	case 1:
		return "==", list[0], true
	}
	sort.Strings(list)
	quoted := make([]string, len(list))
	for i, n := range list {
		quoted[i] = regexp.QuoteMeta(n)
	}
	return "=~", "^(" + strings.Join(quoted, "|") + ")$", true
}

type siteQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// siteNAS lists the NAS identifiers of the org's enabled routers in siteID.
func siteNAS(ctx context.Context, q siteQuerier, orgID, siteID uuid.UUID) ([]string, error) {
	rows, err := q.Query(ctx, `
		SELECT nas_identifier FROM routers
		WHERE org_id = $1 AND site_id = $2 AND status <> 'disabled' AND COALESCE(nas_identifier, '') <> ''
	`, orgID, siteID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// voucherNASCheck is the NAS row for a voucher grant at routerID: every
// enabled router of that router's site, always including routerID's own NAS.
func voucherNASCheck(ctx context.Context, q siteQuerier, orgID, routerID uuid.UUID, own string) (string, string, bool) {
	var siteID uuid.UUID
	rows, err := q.Query(ctx, `SELECT site_id FROM routers WHERE id = $1 AND org_id = $2`, routerID, orgID)
	if err == nil {
		if rows.Next() {
			_ = rows.Scan(&siteID)
		}
		rows.Close()
	}
	list := []string{own}
	if siteID != uuid.Nil {
		if nas, err := siteNAS(ctx, q, orgID, siteID); err == nil {
			list = append(list, nas...)
		}
	}
	return SiteNASCheck(list)
}

// RefreshSiteNAS rewrites the NAS-Identifier check of every live voucher
// grant in a site after its router set changed (router added, removed,
// disabled or re-enabled). Payment and device grants stay router-pinned.
// Returns how many grants were rewritten.
func RefreshSiteNAS(ctx context.Context, q siteQuerier, orgID, siteID uuid.UUID) (int, error) {
	rows, err := q.Query(ctx, `
		SELECT e.radius_username, COALESCE(r.nas_identifier, '')
		FROM entitlements e
		JOIN routers r ON r.id = e.router_id AND r.org_id = e.org_id
		WHERE e.org_id = $1 AND r.site_id = $2 AND e.source = 'voucher'
		  AND e.status = 'active' AND e.expires_at > NOW()
		  AND COALESCE(e.radius_username, '') <> ''
	`, orgID, siteID)
	if err != nil {
		return 0, err
	}
	type grant struct{ user, own string }
	var grants []grant
	for rows.Next() {
		var g grant
		if err := rows.Scan(&g.user, &g.own); err != nil {
			rows.Close()
			return 0, err
		}
		grants = append(grants, g)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	nas, err := siteNAS(ctx, q, orgID, siteID)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, g := range grants {
		op, value, ok := SiteNASCheck(append([]string{g.own}, nas...))
		if !ok {
			continue
		}
		// Only grants that already carry a NAS check are rewritten; a grant
		// without one was never site-bound and is left as provisioned.
		tag, err := q.Exec(ctx, `
			UPDATE radcheck SET op = $2, value = $3
			WHERE username = $1 AND attribute = 'NAS-Identifier' AND (op <> $2 OR value <> $3)
		`, g.user, op, value)
		if err != nil {
			return n, err
		}
		if tag.RowsAffected() > 0 {
			n++
		}
	}
	return n, nil
}
