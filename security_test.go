package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestOptionalBasicAuth(t *testing.T) {
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	handler := withOptionalBasicAuth("admin", "secret", inner)

	// /healthz must stay open for Kubernetes probes.
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected /healthz to return 200, got %d", rec.Code)
	}

	// Unauthenticated request to / must return 401.
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without credentials, got %d", rec.Code)
	}

	// Valid credentials must return 200.
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.SetBasicAuth("admin", "secret")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 with valid credentials, got %d", rec.Code)
	}
}

func TestVerifyCSRFToken(t *testing.T) {
	// Missing token must fail.
	req := httptest.NewRequest(http.MethodPost, "/recommendations/rec-1/approve", nil)
	if verifyCSRFToken(req) {
		t.Fatalf("expected missing CSRF token to fail")
	}

	// Mismatched cookie vs form token must fail.
	form := url.Values{"csrf_token": {"wrong"}}
	req = httptest.NewRequest(http.MethodPost, "/recommendations/rec-1/approve", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: csrfCookieName, Value: "expected"})
	if verifyCSRFToken(req) {
		t.Fatalf("expected mismatched CSRF token to fail")
	}

	// Matching cookie vs form token must pass.
	form = url.Values{"csrf_token": {"expected"}}
	req = httptest.NewRequest(http.MethodPost, "/recommendations/rec-1/approve", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: csrfCookieName, Value: "expected"})
	if !verifyCSRFToken(req) {
		t.Fatalf("expected matching CSRF token to pass")
	}
}

func TestWithSecurityHeaders(t *testing.T) {
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	rec := httptest.NewRecorder()
	withSecurityHeaders(inner).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("missing X-Content-Type-Options header")
	}
	if rec.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatalf("missing X-Frame-Options header")
	}
}
