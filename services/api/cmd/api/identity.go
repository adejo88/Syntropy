package main

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/identity"
	"github.com/salanium/syntropy/services/api/internal/identity/authula"
	"github.com/salanium/syntropy/services/api/internal/identity/local"
	"github.com/salanium/syntropy/services/api/internal/platform/config"
	"github.com/salanium/syntropy/services/api/internal/platformadmin"
)

// buildIdentity requires SYNTROPY_IDENTITY_PROVIDER=authula. The local adapter
// parses agent tokens and reads membership. It does not mint a staff session.
// Authula is constructed only after the database URL passes the search-path
// guard. The closer releases that client's pool.
func buildIdentity(ctx context.Context, cfg config.Config, pool *pgxpool.Pool, authSvc *auth.Service, tokenSvc *auth.TokenService) (identity.Provider, func(), platformadmin.StaffPassword, error) {
	if strings.TrimSpace(cfg.IdentityProvider) != "authula" {
		return nil, nil, nil, errors.New("SYNTROPY_IDENTITY_PROVIDER must be authula")
	}
	if strings.TrimSpace(cfg.AuthulaDatabaseURL) == "" {
		return nil, nil, nil, errors.New("SYNTROPY_AUTHULA_DATABASE_URL is required when SYNTROPY_IDENTITY_PROVIDER is authula")
	}
	if strings.TrimSpace(cfg.AuthulaIssuer) == "" || strings.TrimSpace(cfg.AuthulaAudience) == "" {
		return nil, nil, nil, errors.New("SYNTROPY_AUTHULA_ISSUER and SYNTROPY_AUTHULA_AUDIENCE are required when SYNTROPY_IDENTITY_PROVIDER is authula")
	}
	if cfg.AuthulaIssuer == cfg.JWTIssuer || cfg.AuthulaAudience == cfg.JWTAudience {
		return nil, nil, nil, errors.New("authula issuer and audience must differ from the syntropy issuer and audience")
	}
	if strings.TrimSpace(cfg.AuthulaSecret) == "" {
		return nil, nil, nil, errors.New("SYNTROPY_AUTHULA_SECRET is required when SYNTROPY_IDENTITY_PROVIDER is authula")
	}
	idProvider := local.New(authSvc, tokenSvc)
	links := authula.NewPGLinks(pool)
	opened, err := authula.Open(ctx, authula.OpenConfig{
		DSN:        cfg.AuthulaDatabaseURL,
		AppDSN:     cfg.DatabaseURL,
		Secret:     cfg.AuthulaSecret,
		BaseURL:    cfg.PublicAPIBase,
		BasePath:   cfg.AuthulaBasePath,
		Issuer:     cfg.AuthulaIssuer,
		Audience:   cfg.AuthulaAudience,
		AccessTTL:  cfg.JWTAccessTTL,
		RefreshTTL: cfg.JWTRefreshTTL,
	})
	if err != nil {
		return nil, nil, nil, err
	}
	sessions := local.NewSessions(pool)
	binder := local.NewLinks(pool)
	dispatch := identity.DispatchConfig{
		Local:         idProvider,
		Links:         links,
		Users:         local.NewUsers(pool),
		LocalIssuer:   cfg.JWTIssuer,
		AuthulaIssuer: strings.TrimSpace(cfg.AuthulaIssuer),
		Authula:       authula.New(opened, links),
		Provision:     opened,
		Binder:        binder,
		Verifier:      idProvider,
		Members:       idProvider,
		Sessions:      sessions,
		Roles:         idProvider,
		Ender:         opened,
	}
	passwords := authula.StaffPassword{Accounts: opened, Links: links, Binder: binder, Sessions: sessions}
	return identity.NewDispatch(dispatch), func() { _ = opened.Close() }, passwords, nil
}
