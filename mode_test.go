package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

type fakeModeStore struct {
	saved  string
	getErr error
	setErr error
}

func (f *fakeModeStore) GetMode(ctx context.Context) (string, error) {
	return f.saved, f.getErr
}

func (f *fakeModeStore) SetMode(ctx context.Context, mode string) error {
	if f.setErr != nil {
		return f.setErr
	}
	f.saved = mode
	return nil
}

func TestModeController(t *testing.T) {
	mc := NewModeController("")
	if got := mc.Get(); got != ModeTicket {
		t.Fatalf("expected default mode %q, got %q", ModeTicket, got)
	}

	if err := mc.Set(ModeSRE); err != nil {
		t.Fatalf("expected switching to sre to succeed, got: %v", err)
	}
	if got := mc.Get(); got != ModeSRE {
		t.Fatalf("expected mode %q, got %q", ModeSRE, got)
	}

	if err := mc.Set("auto-yolo"); !errors.Is(err, ErrInvalidMode) {
		t.Fatalf("expected ErrInvalidMode for invalid mode, got: %v", err)
	}

	if err := mc.Set(ModeTicket); err != nil {
		t.Fatalf("expected switching back to ticket to succeed, got: %v", err)
	}
}

func TestOptionalBasicAuth_ExemptsGitHubWebhook(t *testing.T) {
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusAccepted)
	})
	handler := withOptionalBasicAuth("admin", "secret", inner)

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/webhooks/github-actions", nil))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("expected /webhooks/github-actions to bypass Basic Auth (202), got %d", rec.Code)
	}
}

func TestModeController_Persistence(t *testing.T) {
	ctx := context.Background()
	store := &fakeModeStore{saved: ModeSRE}

	mc := NewModeController(ModeTicket)
	loaded, restored, err := mc.AttachStore(ctx, store)
	if err != nil {
		t.Fatalf("unexpected AttachStore error: %v", err)
	}
	if !restored || loaded != ModeSRE || mc.Get() != ModeSRE {
		t.Fatalf("expected restored mode %q, got restored=%v loaded=%q current=%q", ModeSRE, restored, loaded, mc.Get())
	}

	if err := mc.Set(ModeTicket); err != nil {
		t.Fatalf("expected Set(ticket) to succeed, got: %v", err)
	}
	if store.saved != ModeTicket || mc.Get() != ModeTicket {
		t.Fatalf("expected both store and memory to be %q, got store=%q mem=%q", ModeTicket, store.saved, mc.Get())
	}

	store.setErr = errors.New("db unavailable")
	if err := mc.Set(ModeSRE); err == nil {
		t.Fatalf("expected Set(sre) to fail when store write fails")
	}
	if mc.Get() != ModeTicket {
		t.Fatalf("expected mode to remain %q after failed persist, got %q", ModeTicket, mc.Get())
	}
}
