package fleet

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/salanium/syntropy/services/api/internal/auditlog"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/radiuswriter"
)

// DeviceClass is the per-class RADIUS profile bucket (audit §8.6).
type DeviceClass string

const (
	DeviceClassPOS     DeviceClass = "pos"
	DeviceClassTV      DeviceClass = "tv"
	DeviceClassCCTV    DeviceClass = "cctv"
	DeviceClassPrinter DeviceClass = "printer"
	DeviceClassOther   DeviceClass = "other"
)

// deviceClassDefaults carries the per-class session semantics from §8.6.
type deviceClassDefaults struct {
	duration time.Duration
	rate     string
}

func deviceDefaults(class DeviceClass) deviceClassDefaults {
	switch class {
	case DeviceClassTV:
		return deviceClassDefaults{duration: 30 * 24 * time.Hour, rate: "8M/4M"} // streaming downstream
	case DeviceClassCCTV:
		return deviceClassDefaults{duration: 365 * 24 * time.Hour, rate: "10M/2M"} // 24/7, upstream-weighted
	case DeviceClassPrinter:
		return deviceClassDefaults{duration: 365 * 24 * time.Hour, rate: "1M/1M"}
	default: // pos / other: bursty, latency-sensitive
		return deviceClassDefaults{duration: 30 * 24 * time.Hour, rate: "1M/1M"}
	}
}

// RegisterDeviceRequest is the admin/portal payload for device onboarding.
type RegisterDeviceRequest struct {
	MAC       string `json:"mac_address"`
	Class     string `json:"class"`
	Name      string `json:"name"`
	PackageID string `json:"package_id,omitempty"` // device plan; empty = class defaults
}

// RegisterDevice creates a registered device + a source='device' entitlement and
// enqueues provisioning. The device MAC authenticates via hotspot login-by=mac
// (HP-16) using the router's MAC-auth password; the NAS-Identifier check item
// binds it to this router (same anti-fraud property as vouchers).
func (s *Service) RegisterDevice(ctx context.Context, orgID, routerID, byUser uuid.UUID, role auth.Role, req RegisterDeviceRequest) (map[string]any, error) {
	if !auth.CanWriteOrg(role) {
		return nil, ErrForbidden
	}
	mac := radiuswriter.NormalizeMAC(req.MAC)
	if mac == "" {
		return nil, fmt.Errorf("%w: mac_address must be 6 octets", ErrInvalidInput)
	}
	class := DeviceClass(strings.ToLower(strings.TrimSpace(req.Class)))
	if class == "" {
		class = DeviceClassPOS
	}
	switch class {
	case DeviceClassPOS, DeviceClassTV, DeviceClassCCTV, DeviceClassPrinter, DeviceClassOther:
	default:
		return nil, fmt.Errorf("%w: unknown device class %q", ErrInvalidInput, class)
	}
	r, err := s.GetRouter(ctx, orgID, routerID)
	if err != nil {
		return nil, err
	}

	var pkgID *uuid.UUID
	snapshot := map[string]any{}
	defaults := deviceDefaults(class)
	snapshot = map[string]any{
		"name":         strings.TrimSpace(req.Name),
		"device_class": string(class),
		"service_type": "hotspot",
		"rate_limit":   defaults.rate,
		"duration_sec": int(defaults.duration.Seconds()),
		"shared_users": 1,
	}
	if strings.TrimSpace(req.PackageID) != "" {
		pid, err := uuid.Parse(strings.TrimSpace(req.PackageID))
		if err != nil {
			return nil, fmt.Errorf("%w: bad package_id", ErrInvalidInput)
		}
		var snap json.RawMessage
		var pkgName, scannedID uuid.UUID
		err = s.pool.QueryRow(ctx, `
			SELECT id, name, jsonb_build_object(
				'name', name, 'service_type', service_type, 'duration_sec', duration_sec,
				'data_bytes', data_bytes, 'rate_limit', rate_limit, 'shared_users', shared_users,
				'fup_rate_limit', fup_rate_limit, 'fup_threshold_bytes', fup_threshold_bytes
			) FROM packages WHERE id = $1 AND org_id = $2
		`, pid, orgID).Scan(&scannedID, &pkgName, &snap)
		pkgID = &scannedID
		if err != nil {
			return nil, fmt.Errorf("%w: package not found in this org", ErrInvalidInput)
		}
		_ = json.Unmarshal(snap, &snapshot)
		snapshot["device_class"] = string(class)
		if strings.TrimSpace(req.Name) != "" {
			snapshot["name"] = strings.TrimSpace(req.Name)
		}
	}
	// MAC-auth password binds this device to the router's hotspot profile.
	macAuthPass, err := s.EnsureMACAuthPassword(ctx, orgID, routerID)
	if err != nil {
		return nil, fmt.Errorf("mac-auth password unavailable: %w", err)
	}
	snapshot["mac_address"] = mac
	snapshot["mac_auth_password"] = macAuthPass
	snapJSON, _ := json.Marshal(snapshot)

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	exp := time.Now().UTC().Add(defaults.duration)
	if d, ok := snapshot["duration_sec"].(float64); ok && d > 0 {
		exp = time.Now().UTC().Add(time.Duration(d) * time.Second)
	}
	var deviceID, entID uuid.UUID
	err = tx.QueryRow(ctx, `
		INSERT INTO devices (org_id, router_id, mac_address, class, name, package_id, created_by_user_id)
		VALUES ($1,$2,$3::macaddr,$4,NULLIF($5,''),$6,$7)
		RETURNING id
	`, orgID, routerID, mac, string(class), strings.TrimSpace(req.Name), pkgID, byUser).Scan(&deviceID)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate") || strings.Contains(err.Error(), "unique") {
			return nil, fmt.Errorf("%w: device already registered on this router", ErrConflict)
		}
		return nil, err
	}
	username := "dev_" + strings.ReplaceAll(deviceID.String(), "-", "")
	err = tx.QueryRow(ctx, `
		INSERT INTO entitlements (
			org_id, router_id, site_id, service_type, source, package_snapshot,
			starts_at, expires_at, status, radius_username
		)
		SELECT $1, r.id, r.site_id, 'hotspot', 'device', $3::jsonb, NOW(), $4, 'pending_fulfillment', $5
		FROM routers r WHERE r.id = $2
		RETURNING id
	`, orgID, routerID, string(snapJSON), exp, username).Scan(&entID)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE devices SET entitlement_id = $2 WHERE id = $1`, deviceID, entID); err != nil {
		return nil, err
	}
	payload, _ := json.Marshal(map[string]string{"entitlement_id": entID.String()})
	if _, err := tx.Exec(ctx, `
		INSERT INTO outbox (org_id, aggregate_type, aggregate_id, event_type, payload)
		VALUES ($1,'entitlement',$2,'provision',$3)
	`, orgID, entID, payload); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO session_bindings (entitlement_id, nas_id, nas_identifier, radius_username, mac_address, updated_at)
		SELECT $2, r.id, r.nas_identifier, $3, $4::macaddr, NOW() FROM routers r WHERE r.id = $1
		ON CONFLICT (entitlement_id) DO UPDATE SET mac_address = EXCLUDED.mac_address, updated_at = NOW()
	`, routerID, entID, username, mac); err != nil {
		return nil, err
	}
	if err := auditlog.Record(ctx, tx, auditlog.Event{
		OrgID:       &orgID,
		ActorUserID: &byUser,
		Action:      "device.register",
		EntityType:  "device",
		EntityID:    &deviceID,
		Metadata: map[string]any{
			"mac_address":    mac,
			"class":          string(class),
			"router_id":      routerID,
			"entitlement_id": entID,
		},
	}); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return map[string]any{
		"device_id":      deviceID,
		"entitlement_id": entID,
		"mac_address":    mac,
		"class":          string(class),
		"status":         "pending_provision",
		"router":         r.NasIdentifier,
		"note":           "Device authenticates by MAC once the router runs bootstrap v10+ (login-by=mac).",
	}, nil
}

// ListDevices returns the registered devices of one router.
func (s *Service) ListDevices(ctx context.Context, orgID, routerID uuid.UUID) ([]map[string]any, error) {
	if _, err := s.GetRouter(ctx, orgID, routerID); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT d.id, d.mac_address::text, d.class, COALESCE(d.name,''), d.status, d.created_at,
		       d.entitlement_id, e.status, e.expires_at
		FROM devices d LEFT JOIN entitlements e ON e.id = d.entitlement_id
		WHERE d.org_id = $1 AND d.router_id = $2
		ORDER BY d.created_at DESC
	`, orgID, routerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, entID uuid.UUID
		var mac, class, name, status string
		var created time.Time
		var entStatus *string
		var expires *time.Time
		if err := rows.Scan(&id, &mac, &class, &name, &status, &created, &entID, &entStatus, &expires); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{
			"id": id, "mac_address": mac, "class": class, "name": name,
			"status": status, "created_at": created,
			"entitlement_id": entID, "entitlement_status": entStatus, "expires_at": expires,
		})
	}
	return out, rows.Err()
}

// RevokeDevice disables the device and disconnects its live session (CoA via
// the outbox revoke path the worker already runs).
func (s *Service) RevokeDevice(ctx context.Context, orgID, deviceID, byUser uuid.UUID, role auth.Role) error {
	if !auth.CanWriteOrg(role) {
		return ErrForbidden
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var entID *uuid.UUID
	err = tx.QueryRow(ctx, `
		UPDATE devices SET status = 'revoked', updated_at = NOW()
		WHERE id = $1 AND org_id = $2 AND status = 'active'
		RETURNING entitlement_id
	`, deviceID, orgID).Scan(&entID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if entID != nil {
		if _, err := tx.Exec(ctx, `
			UPDATE entitlements SET status = 'revoked', updated_at = NOW()
			WHERE id = $1 AND status IN ('active','grace','pending_fulfillment')
		`, *entID); err != nil {
			return err
		}
		payload, _ := json.Marshal(map[string]string{"entitlement_id": entID.String(), "reason": "device_revoked"})
		if _, err := tx.Exec(ctx, `
			INSERT INTO outbox (org_id, aggregate_type, aggregate_id, event_type, payload)
			VALUES ($1,'entitlement',$2,'revoke',$3)
		`, orgID, *entID, payload); err != nil {
			return err
		}
	}
	if err := auditlog.Record(ctx, tx, auditlog.Event{
		OrgID:       &orgID,
		ActorUserID: &byUser,
		Action:      "device.revoke",
		EntityType:  "device",
		EntityID:    &deviceID,
		Metadata:    map[string]any{"entitlement_id": entID},
	}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// onlineDevicesSQL lists open accounting sessions on one router. radacct has
// no org column; the router (already org-checked) is matched by its tunnel
// address, and entitlement details join only within the same org.
const onlineDevicesSQL = `
		SELECT ra.radacctid, ra.username, COALESCE(ra.callingstationid,''),
		       COALESCE(host(ra.framedipaddress),''), ra.acctstarttime, ra.acctupdatetime,
		       COALESCE(ra.acctsessiontime,0),
		       COALESCE(ra.acctinputoctets,0) + COALESCE(ra.acctoutputoctets,0),
		       e.id, e.package_snapshot->>'name'
		FROM radacct ra
		JOIN routers r ON r.id = $2 AND r.org_id = $1 AND r.wg_allowed_ip IS NOT NULL
		LEFT JOIN session_bindings sb ON sb.radius_username = ra.username
		LEFT JOIN entitlements e ON e.id = sb.entitlement_id AND e.org_id = $1
		WHERE ra.acctstoptime IS NULL
		  AND host(ra.nasipaddress) = host(r.wg_allowed_ip)
		ORDER BY ra.acctstarttime DESC NULLS LAST
		LIMIT 500`

// ListOnlineDevices returns devices with an open RADIUS session on the router.
func (s *Service) ListOnlineDevices(ctx context.Context, orgID, routerID uuid.UUID) ([]map[string]any, error) {
	if _, err := s.GetRouter(ctx, orgID, routerID); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, onlineDevicesSQL, orgID, routerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id int64
		var user, mac, ip string
		var start, upd *time.Time
		var secs, octets int64
		var entID *uuid.UUID
		var pkg *string
		if err := rows.Scan(&id, &user, &mac, &ip, &start, &upd, &secs, &octets, &entID, &pkg); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{
			"radacct_id": id, "username": user, "mac_address": mac, "ip_address": ip,
			"started_at": start, "updated_at": upd, "session_time_sec": secs,
			"total_octets": octets, "entitlement_id": entID, "package_name": pkg,
		})
	}
	return out, rows.Err()
}
