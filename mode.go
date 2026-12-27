package main

import (
	"errors"
	"fmt"
	"strings"
	"sync"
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

// ModeController holds the active operating mode safely across goroutines.
type ModeController struct {
	mu   sync.RWMutex
	mode string
}

// NewModeController initializes the controller, defaulting safely to ModeTicket.
func NewModeController(initial string) *ModeController {
	m := strings.ToLower(strings.TrimSpace(initial))
	if m != ModeSRE {
		m = ModeTicket
	}
	return &ModeController{mode: m}
}

// Get returns the current operating mode ("ticket" or "sre").
func (c *ModeController) Get() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.mode
}

// Set switches the operating mode to "ticket" or "sre".
func (c *ModeController) Set(mode string) error {
	m := strings.ToLower(strings.TrimSpace(mode))
	if m != ModeTicket && m != ModeSRE {
		return fmt.Errorf("%w: %q (allowed: ticket, sre)", ErrInvalidMode, mode)
	}
	c.mu.Lock()
	c.mode = m
	c.mu.Unlock()
	return nil
}
