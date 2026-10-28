package customeraccounts

import (
	"context"

	"github.com/google/uuid"
)

func (s *Service) RouterForTest(ctx context.Context, slug string) (uuid.UUID, uuid.UUID, string, error) {
	return s.router(ctx, slug)
}

func (s *Service) RouterBySlugForTest(ctx context.Context, slug string) (uuid.UUID, uuid.UUID, string, error) {
	return s.routerBySlug(ctx, slug)
}
