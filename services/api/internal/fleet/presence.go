package fleet

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
)

// PushTransition decides whether a presence change should wake devices.
// The first observation stores state and does not send.
func PushTransition(previous *string, current string) (string, bool) {
	if previous == nil || *previous == current {
		return "", false
	}
	switch current {
	case "offline":
		return "down", true
	case "online":
		if *previous == "offline" {
			return "back", true
		}
	}
	return "", false
}

// PushBody is the notification sentence for a transition.
func PushBody(site, router, transition string) string {
	if transition == "back" {
		return site + ": " + router + " is back online."
	}
	return site + ": " + router + " is offline."
}

type presenceRow struct {
	RouterID uuid.UUID
	OrgID    uuid.UUID
	Router   string
	SiteID   uuid.UUID
	Site     string
	Current  string
	Previous *string
}

func (s *Service) recordPresence(ctx context.Context) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	rows, err := tx.Query(ctx, `
		SELECT r.id, r.org_id, r.name, si.id, si.name,
		       CASE WHEN r.status = 'online'
		             AND r.last_handshake_at IS NOT NULL
		             AND r.last_handshake_at >= NOW() - INTERVAL '3 minutes'
		            THEN 'online' ELSE 'offline' END,
		       p.presence
		FROM routers r
		JOIN sites si ON si.id = r.site_id
		LEFT JOIN router_presence p ON p.router_id = r.id
		FOR UPDATE OF r
	`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var pending []presenceRow
	for rows.Next() {
		var row presenceRow
		if err := rows.Scan(&row.RouterID, &row.OrgID, &row.Router, &row.SiteID, &row.Site, &row.Current, &row.Previous); err != nil {
			return err
		}
		pending = append(pending, row)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, row := range pending {
		transition, send := PushTransition(row.Previous, row.Current)
		if _, err := tx.Exec(ctx, `
			INSERT INTO router_presence (router_id, presence)
			VALUES ($1, $2)
			ON CONFLICT (router_id) DO UPDATE SET presence = EXCLUDED.presence, updated_at = NOW()
		`, row.RouterID, row.Current); err != nil {
			return err
		}
		if !send {
			continue
		}
		payload, err := json.Marshal(map[string]string{
			"site_id":     row.SiteID.String(),
			"site_name":   row.Site,
			"router_id":   row.RouterID.String(),
			"router_name": row.Router,
			"transition":  transition,
		})
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO outbox (org_id, aggregate_type, aggregate_id, event_type, payload)
			VALUES ($1, 'router', $2, 'router_push', $3)
		`, row.OrgID, row.RouterID, payload); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
