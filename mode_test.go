package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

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
