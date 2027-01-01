package security

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"strings"
)

const CSRFCookieName = "sre_csrf"

func generateCSRFToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// EnsureCSRFCookie returns the existing CSRF cookie token or sets a new one.
func EnsureCSRFCookie(w http.ResponseWriter, r *http.Request) (string, error) {
	if c, err := r.Cookie(CSRFCookieName); err == nil && c.Value != "" {
		return c.Value, nil
	}
	tok, err := generateCSRFToken()
	if err != nil {
		return "", err
	}
	http.SetCookie(w, &http.Cookie{
		Name:     CSRFCookieName,
		Value:    tok,
		Path:     "/",
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteStrictMode,
	})
	return tok, nil
}

// VerifyCSRFToken checks the hidden form field or X-CSRF-Token header against
// the CSRF cookie in constant time.
func VerifyCSRFToken(r *http.Request) bool {
	c, err := r.Cookie(CSRFCookieName)
	if err != nil || c.Value == "" {
		return false
	}
	tok := r.Header.Get("X-CSRF-Token")
	if tok == "" {
		tok = r.FormValue("csrf_token")
	}
	if tok == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(c.Value), []byte(tok)) == 1
}

// VerifyGitHubSignature validates X-Hub-Signature-256 (sha256=...) when a secret is configured.
func VerifyGitHubSignature(secret string, body []byte, sigHeader string) bool {
	if secret == "" {
		return true
	}
	if !strings.HasPrefix(sigHeader, "sha256=") {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	expected := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	return subtle.ConstantTimeCompare([]byte(expected), []byte(sigHeader)) == 1
}

// WithSecurityHeaders adds baseline browser security headers to every response.
func WithSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

// WithOptionalBasicAuth enforces HTTP Basic Auth when username and password are set,
// while keeping /healthz (K8s probes) and /webhooks/github-actions (HMAC auth) exempt.
func WithOptionalBasicAuth(username, password string, next http.Handler) http.Handler {
	if username == "" || password == "" {
		return next
	}
	wantUser := []byte(username)
	wantPass := []byte(password)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" || r.URL.Path == "/webhooks/github-actions" {
			next.ServeHTTP(w, r)
			return
		}
		gotUser, gotPass, ok := r.BasicAuth()
		userMatch := subtle.ConstantTimeCompare([]byte(gotUser), wantUser) == 1
		passMatch := subtle.ConstantTimeCompare([]byte(gotPass), wantPass) == 1
		if !ok || !userMatch || !passMatch {
			w.Header().Set("WWW-Authenticate", `Basic realm="sre-agent"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}
