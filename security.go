package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"strings"
)

const csrfCookieName = "sre_csrf"

// generateCSRFToken returns a cryptographically random 32-byte hex token.
func generateCSRFToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// ensureCSRFCookie returns the existing CSRF cookie token or sets a new one.
func ensureCSRFCookie(w http.ResponseWriter, r *http.Request) (string, error) {
	if c, err := r.Cookie(csrfCookieName); err == nil && c.Value != "" {
		return c.Value, nil
	}
	tok, err := generateCSRFToken()
	if err != nil {
		return "", err
	}
	http.SetCookie(w, &http.Cookie{
		Name:     csrfCookieName,
		Value:    tok,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	return tok, nil
}

// verifyCSRFToken checks the hidden form field against the cookie in constant time.
func verifyCSRFToken(r *http.Request) bool {
	c, err := r.Cookie(csrfCookieName)
	if err != nil || c.Value == "" {
		return false
	}
	formTok := r.FormValue("csrf_token")
	if formTok == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(c.Value), []byte(formTok)) == 1
}

// verifyGitHubSignature validates X-Hub-Signature-256 (sha256=...) when a secret is configured.
func verifyGitHubSignature(secret string, body []byte, sigHeader string) bool {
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

// withSecurityHeaders adds baseline browser security headers to every response.
func withSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

// withOptionalBasicAuth enforces HTTP Basic Auth when username and password are set,
// while keeping /healthz (K8s probes) and /webhooks/github-actions (HMAC auth) exempt.
func withOptionalBasicAuth(username, password string, next http.Handler) http.Handler {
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
