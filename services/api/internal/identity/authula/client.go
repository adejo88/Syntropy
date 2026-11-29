// Package authula is the Authula identity adapter.
//
// The adapter calls a small client. live.go is the in-process client. It is
// constructed only after the database URL passes GuardDSN. This file is the
// client interface and does not open a database.
package authula

import (
	"context"
	"time"
)

// Tokens is an Authula access and refresh pair plus the subject those tokens name.
type Tokens struct {
	AccessToken  string
	RefreshToken string
	ExpiresIn    int
	Subject      string
	SessionID    string
	Email        string
	AuthTime     time.Time
}

// Actor is the person an Authula access token names. Role and organization
// are not taken from Authula.
type Actor struct {
	Subject   string
	SessionID string
	Email     string
	AuthTime  time.Time
}

// Client is the Authula surface this adapter calls.
// Sign-in, refresh, sign-out, and validate are enough. A database outage
// returns identity.ErrProviderUnavailable. A bad password returns
// identity.ErrInvalidCredentials.
type Client interface {
	SignIn(ctx context.Context, email, password, totp string) (Tokens, error)
	Refresh(ctx context.Context, refreshToken string) (Tokens, error)
	SignOut(ctx context.Context, refreshToken string) error
	Validate(ctx context.Context, accessToken string) (Actor, error)
}
