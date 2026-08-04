package socket

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
)

// Error taxonomy (Phase 4 IF-API-ROSAPI).
var (
	ErrWGDown  = errors.New("WG_DOWN")
	ErrROSAuth = errors.New("ROS_AUTH")
	ErrROSFail = errors.New("ROS_FAIL")
	ErrNotImpl = errors.New("ROS_NOT_IMPLEMENTED")
)

// Adapter provisions hotspot/PPPoE users via RouterOS API (socket mode).
// Lab stub logs intended operations; live RouterOS dialer plugs in later.
type Adapter struct {
	// LabInsecure: when true, empty target fails with WG_DOWN; non-empty succeeds.
	LabInsecure bool
}

// NewAdapter constructs socket Adapter for lab.
func NewAdapter() *Adapter {
	return &Adapter{LabInsecure: true}
}

// ProvisionUser creates/updates access on NAS over WG.
func (a *Adapter) ProvisionUser(ctx context.Context, targetIP, username, password, rate string, sessionTimeout int) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	targetIP = strings.TrimSpace(targetIP)
	if targetIP == "" {
		return fmt.Errorf("%w: empty WG peer address", ErrWGDown)
	}
	slog.Info("socket provision",
		"target", targetIP,
		"user", username,
		"rate", rate,
		"timeout", sessionTimeout,
		"component", "socket",
	)
	// Lab: succeed without live ROS so socket-mode routers can fulfill.
	if a.LabInsecure {
		return nil
	}
	return fmt.Errorf("%w: live RouterOS dialer not configured", ErrNotImpl)
}

// DisableUser removes access.
func (a *Adapter) DisableUser(ctx context.Context, targetIP, username string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if strings.TrimSpace(targetIP) == "" {
		return fmt.Errorf("%w: empty WG peer address", ErrWGDown)
	}
	slog.Info("socket disable", "target", targetIP, "user", username, "component", "socket")
	if a.LabInsecure {
		return nil
	}
	return fmt.Errorf("%w: live RouterOS dialer not configured", ErrNotImpl)
}

// KickUser disconnects active session.
func (a *Adapter) KickUser(ctx context.Context, targetIP, username string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if strings.TrimSpace(targetIP) == "" {
		return fmt.Errorf("%w: empty WG peer address", ErrWGDown)
	}
	slog.Info("socket kick", "target", targetIP, "user", username, "component", "socket")
	if a.LabInsecure {
		return nil
	}
	return fmt.Errorf("%w: live RouterOS dialer not configured", ErrNotImpl)
}

// Code extracts taxonomy code from error for API envelopes.
func Code(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrWGDown):
		return "WG_DOWN"
	case errors.Is(err, ErrROSAuth):
		return "ROS_AUTH"
	case errors.Is(err, ErrROSFail):
		return "ROS_FAIL"
	case errors.Is(err, ErrNotImpl):
		return "ROS_NOT_IMPLEMENTED"
	default:
		return "ROS_FAIL"
	}
}
