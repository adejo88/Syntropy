package fleet

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/radiuswriter"
)

// AccessPoint is a bridged radio whose own MAC skips the hotspot. Client
// phones on its SSID stay on the captive portal.
type AccessPoint struct {
	ID         uuid.UUID  `json:"id"`
	Name       string     `json:"name"`
	MACAddress string     `json:"mac_address"`
	AppliedAt  *time.Time `json:"applied_at,omitempty"`
	Applied    bool       `json:"applied"`
	CreatedAt  time.Time  `json:"created_at"`
}

// AddAccessPointRequest is the router-management form.
type AddAccessPointRequest struct {
	Name       string `json:"name"`
	MACAddress string `json:"mac_address"`
}

func accessPointComment(id uuid.UUID) string {
	return "syntropy-ap-" + strings.ReplaceAll(id.String(), "-", "")
}

// AccessPointBypassOps installs a MikroTik hotspot bypass for one AP MAC.
// Removals first make a repeat push replace any older row for the same MAC.
func AccessPointBypassOps(id uuid.UUID, mac string) []ConfigOp {
	comment := accessPointComment(id)
	return []ConfigOp{
		rmWhere("/ip/hotspot/ip-binding", map[string]string{"comment": comment}),
		rmWhere("/ip/hotspot/ip-binding", map[string]string{"mac-address": mac}),
		addOp("/ip/hotspot/ip-binding", map[string]string{
			"mac-address": mac,
			"type":        "bypassed",
			"comment":     comment,
		}),
	}
}

// AccessPointClearOps removes the bypass for one AP.
func AccessPointClearOps(id uuid.UUID, mac string) []ConfigOp {
	return []ConfigOp{
		rmWhere("/ip/hotspot/ip-binding", map[string]string{"comment": accessPointComment(id)}),
		rmWhere("/ip/hotspot/ip-binding", map[string]string{"mac-address": mac}),
	}
}

func validateAccessPointName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 40 {
		return "", fmt.Errorf("%w: name is required and must be 40 characters or fewer", ErrInvalidInput)
	}
	if strings.ContainsAny(name, "\r\n\t") {
		return "", fmt.Errorf("%w: name cannot contain line breaks", ErrInvalidInput)
	}
	return name, nil
}

func (s *Service) ListAccessPoints(ctx context.Context, orgID, routerID uuid.UUID) ([]AccessPoint, error) {
	if _, err := s.GetRouter(ctx, orgID, routerID); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, name, mac_address, applied_at, created_at
		FROM router_access_points
		WHERE org_id = $1 AND router_id = $2
		ORDER BY created_at ASC
	`, orgID, routerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AccessPoint
	for rows.Next() {
		var ap AccessPoint
		if err := rows.Scan(&ap.ID, &ap.Name, &ap.MACAddress, &ap.AppliedAt, &ap.CreatedAt); err != nil {
			return nil, err
		}
		ap.Applied = ap.AppliedAt != nil
		out = append(out, ap)
	}
	if out == nil {
		out = []AccessPoint{}
	}
	return out, rows.Err()
}

// AddAccessPoint records the AP and pushes the hotspot bypass when the tunnel is up.
func (s *Service) AddAccessPoint(ctx context.Context, orgID, routerID uuid.UUID, role auth.Role, req AddAccessPointRequest) (AccessPoint, PushOutcome, error) {
	if !auth.CanWriteOrg(role) {
		return AccessPoint{}, PushOutcome{}, ErrForbidden
	}
	name, err := validateAccessPointName(req.Name)
	if err != nil {
		return AccessPoint{}, PushOutcome{}, err
	}
	mac := radiuswriter.NormalizeMAC(req.MACAddress)
	if mac == "" {
		return AccessPoint{}, PushOutcome{}, fmt.Errorf("%w: mac_address must be 6 octets", ErrInvalidInput)
	}
	if _, err := s.GetRouter(ctx, orgID, routerID); err != nil {
		return AccessPoint{}, PushOutcome{}, err
	}
	var existing uuid.UUID
	err = s.pool.QueryRow(ctx, `
		SELECT id FROM router_access_points WHERE router_id = $1 AND mac_address = $2
	`, routerID, mac).Scan(&existing)
	if err == nil {
		return AccessPoint{}, PushOutcome{}, fmt.Errorf("%w: this access point is already on the router", ErrConflict)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return AccessPoint{}, PushOutcome{}, err
	}
	ap := AccessPoint{ID: uuid.New(), Name: name, MACAddress: mac, CreatedAt: time.Now().UTC()}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO router_access_points (id, org_id, router_id, name, mac_address, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)
	`, ap.ID, orgID, routerID, ap.Name, ap.MACAddress, ap.CreatedAt)
	if err != nil {
		return AccessPoint{}, PushOutcome{}, err
	}
	push, err := s.PushRouterOps(ctx, orgID, routerID, role, AccessPointBypassOps(ap.ID, ap.MACAddress))
	if err != nil {
		return ap, PushOutcome{}, err
	}
	if push.Applied {
		now := time.Now().UTC()
		_, _ = s.pool.Exec(ctx, `UPDATE router_access_points SET applied_at = $2 WHERE id = $1`, ap.ID, now)
		ap.AppliedAt = &now
		ap.Applied = true
	}
	return ap, push, nil
}

// RetryAccessPointBypass pushes the bypass again for an AP already on file.
func (s *Service) RetryAccessPointBypass(ctx context.Context, orgID, routerID, apID uuid.UUID, role auth.Role) (AccessPoint, PushOutcome, error) {
	if !auth.CanWriteOrg(role) {
		return AccessPoint{}, PushOutcome{}, ErrForbidden
	}
	ap, err := s.getAccessPoint(ctx, orgID, routerID, apID)
	if err != nil {
		return AccessPoint{}, PushOutcome{}, err
	}
	push, err := s.PushRouterOps(ctx, orgID, routerID, role, AccessPointBypassOps(ap.ID, ap.MACAddress))
	if err != nil {
		return ap, PushOutcome{}, err
	}
	if push.Applied {
		now := time.Now().UTC()
		_, _ = s.pool.Exec(ctx, `UPDATE router_access_points SET applied_at = $2 WHERE id = $1`, ap.ID, now)
		ap.AppliedAt = &now
		ap.Applied = true
	}
	return ap, push, nil
}

// RemoveAccessPoint clears the bypass, then forgets the AP. An AP whose bypass
// is already on the router is kept when the tunnel cannot take the binding off.
func (s *Service) RemoveAccessPoint(ctx context.Context, orgID, routerID, apID uuid.UUID, role auth.Role) (PushOutcome, error) {
	if !auth.CanWriteOrg(role) {
		return PushOutcome{}, ErrForbidden
	}
	ap, err := s.getAccessPoint(ctx, orgID, routerID, apID)
	if err != nil {
		return PushOutcome{}, err
	}
	var push PushOutcome
	if ap.Applied {
		push, err = s.PushRouterOps(ctx, orgID, routerID, role, AccessPointClearOps(ap.ID, ap.MACAddress))
		if err != nil {
			return PushOutcome{}, err
		}
		if !push.Applied {
			if push.Reason == "" {
				push.Reason = "router offline or management tunnel unavailable"
			}
			return push, fmt.Errorf("%w: bypass is still on the router (%s)", ErrConflict, push.Reason)
		}
	}
	_, err = s.pool.Exec(ctx, `DELETE FROM router_access_points WHERE id = $1 AND org_id = $2`, ap.ID, orgID)
	return push, err
}

func (s *Service) getAccessPoint(ctx context.Context, orgID, routerID, apID uuid.UUID) (AccessPoint, error) {
	var ap AccessPoint
	err := s.pool.QueryRow(ctx, `
		SELECT id, name, mac_address, applied_at, created_at
		FROM router_access_points
		WHERE id = $1 AND org_id = $2 AND router_id = $3
	`, apID, orgID, routerID).Scan(&ap.ID, &ap.Name, &ap.MACAddress, &ap.AppliedAt, &ap.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return AccessPoint{}, ErrNotFound
	}
	if err != nil {
		return AccessPoint{}, err
	}
	ap.Applied = ap.AppliedAt != nil
	return ap, nil
}
