package security

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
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
	handler := WithOptionalBasicAuth("admin", "secret", inner)

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected /healthz to return 200, got %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without credentials, got %d", rec.Code)
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.SetBasicAuth("admin", "secret")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 with valid credentials, got %d", rec.Code)
	}
}

func TestOptionalBasicAuth_ExemptsGitHubWebhook(t *testing.T) {
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusAccepted)
	})
	handler := WithOptionalBasicAuth("admin", "secret", inner)

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/webhooks/github-actions", nil))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("expected /webhooks/github-actions to bypass Basic Auth (202), got %d", rec.Code)
	}
}

func TestVerifyCSRFToken(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/recommendations/rec-1/approve", nil)
	if VerifyCSRFToken(req) {
		t.Fatalf("expected missing CSRF token to fail")
	}

	form := url.Values{"csrf_token": {"wrong"}}
	req = httptest.NewRequest(http.MethodPost, "/recommendations/rec-1/approve", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: CSRFCookieName, Value: "expected"})
	if VerifyCSRFToken(req) {
		t.Fatalf("expected mismatched CSRF token to fail")
	}

	form = url.Values{"csrf_token": {"expected"}}
	req = httptest.NewRequest(http.MethodPost, "/recommendations/rec-1/approve", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: CSRFCookieName, Value: "expected"})
	if !VerifyCSRFToken(req) {
		t.Fatalf("expected matching CSRF token to pass")
	}
}

func TestWithSecurityHeaders(t *testing.T) {
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	rec := httptest.NewRecorder()
	WithSecurityHeaders(inner).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("missing X-Content-Type-Options header")
	}
	if rec.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatalf("missing X-Frame-Options header")
	}
}

func TestVerifyGitHubSignature(t *testing.T) {
	secret := "test-secret"
	body := []byte(`{"repo":"org/backend","actor":"bob","status":"failure","logs":"OOMKilled"}`)

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	goodSig := "sha256=" + hex.EncodeToString(mac.Sum(nil))

	if !VerifyGitHubSignature(secret, body, goodSig) {
		t.Fatalf("expected valid HMAC signature to pass")
	}
	if VerifyGitHubSignature(secret, body, "sha256=deadbeef") {
		t.Fatalf("expected invalid HMAC signature to fail")
	}
	if VerifyGitHubSignature(secret, body, "") {
		t.Fatalf("expected empty signature to fail when secret is set")
	}
	if !VerifyGitHubSignature("", body, "") {
		t.Fatalf("expected signature check to skip when secret is empty")
	}
}
