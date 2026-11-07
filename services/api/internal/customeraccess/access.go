// Package customeraccess carries customer identity independently of operator
// JWTs and enforces ownership at every legacy credential-reveal seam.
package customeraccess

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var ErrDenied = errors.New("customer account authentication required")

type Principal struct{ OrgID, AccountID, SessionID uuid.UUID }
type key struct{}

func WithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, key{}, p)
}
func From(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(key{}).(Principal)
	return p, ok && p.AccountID != uuid.Nil
}
func Owner(ctx context.Context, org uuid.UUID) (any, error) {
	p, ok := From(ctx)
	if !ok {
		return nil, nil
	}
	if p.OrgID != org {
		return nil, ErrDenied
	}
	return p.AccountID, nil
}

type Querier interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func Check(ctx context.Context, db Querier, kind string, id uuid.UUID) error {
	var org uuid.UUID
	var owner *uuid.UUID
	q := `SELECT org_id, customer_account_id FROM syntropy_entitlement_org($1)`
	if kind == "intent" {
		q = `SELECT org_id, customer_account_id FROM syntropy_payment_intent_org($1)`
	}
	if err := db.QueryRow(ctx, q, id).Scan(&org, &owner); err != nil {
		return ErrDenied
	}
	p, ok := From(ctx)
	if owner == nil {
		if ok && p.OrgID != org {
			return ErrDenied
		}
		return nil
	}
	if !ok || p.OrgID != org || p.AccountID != *owner {
		return ErrDenied
	}
	return nil
}
