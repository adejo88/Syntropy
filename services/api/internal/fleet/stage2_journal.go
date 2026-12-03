package fleet

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/salanium/syntropy/services/api/internal/kms"
)

func (s *Service) currentStage2SpecForQueue(ctx context.Context, orgID, routerID uuid.UUID) Stage2Spec {
	var raw []byte
	if err := s.pool.QueryRow(ctx, `
		SELECT COALESCE(stage2_spec, 'null'::jsonb) FROM routers WHERE id = $1 AND org_id = $2
	`, routerID, orgID).Scan(&raw); err != nil {
		return Stage2Spec{}
	}
	spec, _ := parseSpec(raw)
	return spec
}

type stage2ApplyRecord struct {
	ID          uuid.UUID
	RouterID    uuid.UUID
	SpecVersion int64
	SpecHash    string
	Spec        Stage2Spec
	Status      string
	CurrentStep int
}

func stage2SpecHash(spec Stage2Spec) string {
	raw, _ := json.Marshal(spec.RedactSecrets())
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func (s *Service) createStage2Apply(ctx context.Context, orgID, routerID uuid.UUID, spec Stage2Spec) (uuid.UUID, error) {
	spec.Normalize()
	var existing uuid.UUID
	err := s.pool.QueryRow(ctx, `
		SELECT id FROM router_stage2_applies
		WHERE router_id = $1 AND org_id = $2 AND status IN ('queued', 'running')
		ORDER BY created_at DESC LIMIT 1
	`, routerID, orgID).Scan(&existing)
	if err == nil {
		return existing, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, err
	}

	var version int64
	if err := s.pool.QueryRow(ctx, `
		UPDATE routers SET stage2_spec_version = COALESCE(stage2_spec_version, 0) + 1
		WHERE id = $1 AND org_id = $2
		RETURNING stage2_spec_version
	`, routerID, orgID).Scan(&version); err != nil {
		return uuid.Nil, err
	}

	redacted, _ := json.Marshal(spec.RedactSecrets())
	full, _ := json.Marshal(spec)
	var (
		ct, dek       []byte
		keyID         string
		keyVer        int
		specJSON      = redacted
		specCipherAAD = kms.AAD(orgID, kms.PurposeStage2Spec)
	)
	if s.kms != nil {
		env, err := s.kms.Encrypt(full, specCipherAAD)
		if err != nil {
			return uuid.Nil, err
		}
		ct, dek, keyID, keyVer = env.Ciphertext, env.DEKWrapped, env.KeyID, env.KeyVersion
	} else {
		// Lab without KMS cannot redact the executable snapshot: PPPoE credentials
		// must still be available to the worker. Production always uses KMS.
		specJSON = full
	}

	var id uuid.UUID
	err = s.pool.QueryRow(ctx, `
		INSERT INTO router_stage2_applies (
			org_id, router_id, spec_version, spec_hash, spec_json,
			spec_ciphertext, spec_dek_wrapped, spec_kms_key_id, spec_kms_key_version
		) VALUES ($1,$2,$3,$4,$5::jsonb,$6,$7,$8,$9)
		RETURNING id
	`, orgID, routerID, version, stage2SpecHash(spec), specJSON, ct, dek, keyID, keyVer).Scan(&id)
	return id, err
}

func (s *Service) loadStage2Apply(ctx context.Context, orgID, applyID uuid.UUID) (stage2ApplyRecord, error) {
	var (
		rec            stage2ApplyRecord
		redacted, full []byte
		ct, dek        []byte
		keyID          *string
		keyVer         *int
	)
	err := s.pool.QueryRow(ctx, `
		SELECT id, router_id, spec_version, spec_hash, spec_json,
		       spec_ciphertext, spec_dek_wrapped, spec_kms_key_id, spec_kms_key_version,
		       status, current_step
		FROM router_stage2_applies WHERE id = $1 AND org_id = $2
	`, applyID, orgID).Scan(&rec.ID, &rec.RouterID, &rec.SpecVersion, &rec.SpecHash, &redacted,
		&ct, &dek, &keyID, &keyVer, &rec.Status, &rec.CurrentStep)
	if err != nil {
		return rec, err
	}
	if len(ct) > 0 && s.kms != nil {
		pt, err := s.kms.Decrypt(kms.Envelope{
			Ciphertext: ct, DEKWrapped: dek, KeyID: derefStr(keyID), KeyVersion: derefInt(keyVer),
		}, kms.AAD(orgID, kms.PurposeStage2Spec))
		if err != nil {
			return rec, err
		}
		full = pt
	} else {
		full = redacted
	}
	if err := json.Unmarshal(full, &rec.Spec); err != nil {
		return rec, err
	}
	rec.Spec.Normalize()
	return rec, nil
}

func (s *Service) acquireStage2Lease(ctx context.Context, applyID uuid.UUID) error {
	if applyID == uuid.Nil {
		return nil
	}
	var token uuid.UUID
	err := s.pool.QueryRow(ctx, `
		UPDATE router_stage2_applies
		SET lease_token = gen_random_uuid(), lease_expires_at = NOW() + INTERVAL '2 minutes'
		WHERE id = $1 AND (lease_expires_at IS NULL OR lease_expires_at < NOW())
		RETURNING lease_token
	`, applyID).Scan(&token)
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("stage2 apply is already in progress")
	}
	return err
}

func (s *Service) markStage2ApplyRunning(ctx context.Context, applyID uuid.UUID) error {
	if err := s.acquireStage2Lease(ctx, applyID); err != nil {
		return err
	}
	_, err := s.pool.Exec(ctx, `
		UPDATE router_stage2_applies
		SET status = 'running', attempt = attempt + 1,
		    started_at = COALESCE(started_at, NOW()), finished_at = NULL
		WHERE id = $1
	`, applyID)
	return err
}

func (s *Service) recordStage2Step(ctx context.Context, applyID uuid.UUID, stepIndex int, stepID string, opIndex *int, status, errText, note string) error {
	if applyID == uuid.Nil {
		return nil
	}
	idx := -1
	if opIndex != nil {
		idx = *opIndex
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO router_stage2_step_results (apply_id, step_index, step_id, op_index, status, error, note)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
		ON CONFLICT (apply_id, step_index, step_id, op_index) DO UPDATE
		SET status = EXCLUDED.status, error = EXCLUDED.error, note = EXCLUDED.note, attempted_at = NOW()
	`, applyID, stepIndex, stepID, idx, status, errText, note)
	return err
}

func (s *Service) finishStage2Apply(ctx context.Context, applyID uuid.UUID, status, errorClass, errorText string) error {
	if applyID == uuid.Nil {
		return nil
	}
	_, err := s.pool.Exec(ctx, `
		UPDATE router_stage2_applies
		SET status = $2, last_error_class = NULLIF($3, ''), last_error = NULLIF($4, ''),
		    finished_at = NOW(), lease_token = NULL, lease_expires_at = NULL
		WHERE id = $1
	`, applyID, status, errorClass, errorText)
	return err
}

func (s *Service) latestStage2Apply(ctx context.Context, orgID, routerID uuid.UUID) (*Stage2ApplyInfo, error) {
	var out Stage2ApplyInfo
	var id uuid.UUID
	var errorClass, errorText, finishedAt any
	err := s.pool.QueryRow(ctx, `
		SELECT id, spec_version, spec_hash, status, current_step, attempt,
		       COALESCE(last_error_class, ''), COALESCE(last_error, ''), created_at, finished_at
		FROM router_stage2_applies
		WHERE org_id = $1 AND router_id = $2
		ORDER BY created_at DESC LIMIT 1
	`, orgID, routerID).Scan(&id, &out.SpecVersion, &out.SpecHash, &out.Status,
		&out.CurrentStep, &out.Attempt, &errorClass, &errorText, &out.CreatedAt, &finishedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out.ID = id.String()
	out.LastErrorClass, _ = errorClass.(string)
	out.LastError, _ = errorText.(string)
	if finishedAt != nil {
		if t, ok := finishedAt.(time.Time); ok {
			out.FinishedAt = &t
		}
	}
	return &out, nil
}

func (s *Service) updateStage2Cursor(ctx context.Context, routerID, applyID uuid.UUID, cursor int, detail string) error {
	if _, err := s.pool.Exec(ctx, `
		UPDATE routers SET stage2_cursor = $2, stage_detail = $3, stage_updated_at = NOW(), updated_at = NOW()
		WHERE id = $1
	`, routerID, cursor, detail); err != nil {
		return err
	}
	if applyID != uuid.Nil {
		_, err := s.pool.Exec(ctx, `UPDATE router_stage2_applies SET current_step = $2 WHERE id = $1`, applyID, cursor)
		return err
	}
	return nil
}

func stage2FailurePolicy(stepID, reason string) string {
	if IsTransientStage2Error(reason) {
		return "retry"
	}
	if stepID == "wan" {
		return "manual"
	}
	// Hotspot/RADIUS/firewall verification failures hold by default. Destructive
	// inverse plans stay disabled until each one is proven safe on hardware.
	return "hold"
}

func (s *Service) failStage2WithApply(ctx context.Context, routerID, applyID uuid.UUID, stepIndex int, step Stage2Step, reason string) error {
	_ = s.recordStage2Step(ctx, applyID, stepIndex, step.ID, nil, "failed", reason, "failure_policy="+stage2FailurePolicy(step.ID, reason))
	_ = s.finishStage2Apply(ctx, applyID, "failed", stage2ErrorClass(reason), reason)
	return s.failStage2(ctx, routerID, step, reason)
}

// IsTransientStage2Error reports failures that are safe for the outbox worker
// to retry with its normal bounded exponential backoff.
func IsTransientStage2Error(msg string) bool {
	switch stage2ErrorClass(msg) {
	case "offline", "rebooted":
		return true
	default:
		return false
	}
}

func stage2ErrorClass(msg string) string {
	m := strings.ToLower(msg)
	switch {
	case strings.Contains(m, "invalid user") || strings.Contains(m, "login failed"):
		return "credentials"
	case strings.Contains(m, "permission") || strings.Contains(m, "not enough permissions"):
		return "permission"
	case strings.Contains(m, "invalid") || strings.Contains(m, "validation") || strings.Contains(m, "required"):
		return "invalid_spec"
	case strings.Contains(m, "verification"):
		return "verification_failed"
	case strings.Contains(m, "reboot"):
		return "rebooted"
	case isTunnelTimeout(m):
		return "offline"
	default:
		return "trap"
	}
}
