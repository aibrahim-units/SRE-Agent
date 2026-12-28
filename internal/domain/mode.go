package domain

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

const (
	// ModeTicket is the default DevOps mode: create Jira tickets & notify Slack
	// for manual investigation. Remediation execution is blocked.
	ModeTicket = "ticket"

	// ModeSRE is the vacation/on-call mode: enables HITL approval execution
	// (still gated by guardrails and EXECUTE_MODE).
	ModeSRE = "sre"
)

// ErrInvalidMode is returned when attempting to switch to an unsupported agent mode.
var ErrInvalidMode = errors.New("invalid agent mode")

// ModeStore persists the active operating mode across restarts.
type ModeStore interface {
	GetMode(ctx context.Context) (string, error)
	SetMode(ctx context.Context, mode string) error
}

// ModeController holds the active operating mode safely across goroutines.
type ModeController struct {
	mu    sync.RWMutex
	mode  string
	store ModeStore
}

// NewModeController initializes the controller, defaulting safely to ModeTicket.
func NewModeController(initial string) *ModeController {
	m := strings.ToLower(strings.TrimSpace(initial))
	if m != ModeSRE {
		m = ModeTicket
	}
	return &ModeController{mode: m}
}

// AttachStore connects an optional persistence backend and loads any saved mode.
// Returns (loadedMode, true, nil) when a valid mode was restored from storage.
func (c *ModeController) AttachStore(ctx context.Context, store ModeStore) (string, bool, error) {
	if store == nil {
		return c.Get(), false, nil
	}
	saved, err := store.GetMode(ctx)
	if err != nil {
		return "", false, fmt.Errorf("load persisted agent mode: %w", err)
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	c.store = store

	m := strings.ToLower(strings.TrimSpace(saved))
	if m == ModeTicket || m == ModeSRE {
		c.mode = m
		return m, true, nil
	}
	return c.mode, false, nil
}

// Get returns the current operating mode ("ticket" or "sre").
func (c *ModeController) Get() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.mode
}

// Set switches the operating mode to "ticket" or "sre".
// When a ModeStore is attached, persistence must succeed before memory updates.
func (c *ModeController) Set(mode string) error {
	m := strings.ToLower(strings.TrimSpace(mode))
	if m != ModeTicket && m != ModeSRE {
		return fmt.Errorf("%w: %q (allowed: ticket, sre)", ErrInvalidMode, mode)
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if c.store != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := c.store.SetMode(ctx, m); err != nil {
			return fmt.Errorf("persist agent mode %q: %w", m, err)
		}
	}

	c.mode = m
	return nil
}
