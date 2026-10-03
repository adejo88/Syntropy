package push

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = errors.New("not found")

type Device struct {
	ID         uuid.UUID `json:"id"`
	Platform   string    `json:"platform"`
	AppVersion string    `json:"app_version"`
	Token      string    `json:"-"`
}

type Service struct{ pool *pgxpool.Pool }

func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

func (s *Service) Upsert(ctx context.Context, orgID, userID uuid.UUID, platform, token, version string) (Device, error) {
	var d Device
	err := s.pool.QueryRow(ctx, `
		INSERT INTO member_push_devices (org_id, user_id, platform, push_token, app_version)
		VALUES ($1,$2,$3,$4,$5)
		ON CONFLICT (user_id, platform, push_token)
		DO UPDATE SET org_id = EXCLUDED.org_id, app_version = EXCLUDED.app_version, updated_at = NOW()
		RETURNING id, platform, app_version
	`, orgID, userID, platform, token, version).Scan(&d.ID, &d.Platform, &d.AppVersion)
	d.Token = token
	return d, err
}

func (s *Service) Delete(ctx context.Context, userID, id uuid.UUID) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM member_push_devices WHERE id = $1 AND user_id = $2`, id, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Service) ListByOrg(ctx context.Context, orgID uuid.UUID) ([]Device, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, platform, app_version, push_token FROM member_push_devices WHERE org_id = $1
	`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Device
	for rows.Next() {
		var d Device
		if err := rows.Scan(&d.ID, &d.Platform, &d.AppVersion, &d.Token); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Service) DeleteToken(ctx context.Context, id uuid.UUID) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM member_push_devices WHERE id = $1`, id)
	return err
}
