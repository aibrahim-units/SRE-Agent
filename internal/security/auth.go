package security

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	SessionCookieName = "sre_session"
	SessionAbsoluteTTL = 8 * time.Hour
	SessionIdleTTL     = 30 * time.Minute

	maxActiveSessions = 256
	maxFailedAttempts = 5
	lockoutWindow     = 15 * time.Minute
)

type sessionRecord struct {
	username  string
	createdAt time.Time
	lastSeen  time.Time
}

type failRecord struct {
	count       int
	windowStart time.Time
	lockedUntil time.Time
}

// SessionManager provides hardened server-side opaque sessions and per-IP
// brute-force rate limiting with zero external dependencies.
type SessionManager struct {
	username []byte
	password []byte
	enabled  bool
	now      func() time.Time

	mu       sync.Mutex
	sessions map[[32]byte]sessionRecord
	failures map[string]failRecord
}

func NewSessionManager(username, password string) *SessionManager {
	enabled := username != "" && password != ""
	return &SessionManager{
		username: []byte(username),
		password: []byte(password),
		enabled:  enabled,
		now:      time.Now,
		sessions: make(map[[32]byte]sessionRecord),
		failures: make(map[string]failRecord),
	}
}

func (m *SessionManager) Enabled() bool {
	return m.enabled
}

func hashToken(raw string) [32]byte {
	return sha256.Sum256([]byte(raw))
}

func IsSecureRequest(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https")
}

func ClientIP(r *http.Request) string {
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		first := strings.TrimSpace(strings.Split(xff, ",")[0])
		if ip := net.ParseIP(first); ip != nil {
			return ip.String()
		}
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil && host != "" {
		return host
	}
	return strings.TrimSpace(r.RemoteAddr)
}

func (m *SessionManager) pruneLocked(now time.Time) {
	for k, s := range m.sessions {
		if now.Sub(s.createdAt) > SessionAbsoluteTTL || now.Sub(s.lastSeen) > SessionIdleTTL {
			delete(m.sessions, k)
		}
	}
	for ip, f := range m.failures {
		if !f.lockedUntil.IsZero() && now.After(f.lockedUntil) {
			delete(m.failures, ip)
		} else if f.lockedUntil.IsZero() && now.Sub(f.windowStart) > lockoutWindow {
			delete(m.failures, ip)
		}
	}
}

// CheckLockout returns remaining lockout seconds if the client IP is rate-limited.
func (m *SessionManager) CheckLockout(ip string) (bool, int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	m.pruneLocked(now)
	f, ok := m.failures[ip]
	if !ok || f.lockedUntil.IsZero() || !now.Before(f.lockedUntil) {
		return false, 0
	}
	secs := int(f.lockedUntil.Sub(now).Seconds())
	if secs < 1 {
		secs = 1
	}
	return true, secs
}

func (m *SessionManager) recordFailure(ip string) (locked bool, retryAfter int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	f := m.failures[ip]
	if f.windowStart.IsZero() || now.Sub(f.windowStart) > lockoutWindow {
		f = failRecord{windowStart: now}
	}
	f.count++
	if f.count >= maxFailedAttempts {
		f.lockedUntil = now.Add(lockoutWindow)
		m.failures[ip] = f
		return true, int(lockoutWindow.Seconds())
	}
	m.failures[ip] = f
	return false, 0
}

func (m *SessionManager) clearFailures(ip string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.failures, ip)
}

// VerifyCredentials checks username and password in constant time.
func (m *SessionManager) VerifyCredentials(username, password string) bool {
	if !m.enabled {
		return false
	}
	userMatch := subtle.ConstantTimeCompare([]byte(username), m.username) == 1
	passMatch := subtle.ConstantTimeCompare([]byte(password), m.password) == 1
	return userMatch && passMatch
}

// Authenticate verifies credentials with brute-force protection and issues an
// opaque server-side session cookie (only SHA-256 hash stored in memory).
func (m *SessionManager) Authenticate(w http.ResponseWriter, r *http.Request, username, password string) (status int, retryAfter int) {
	ip := ClientIP(r)
	if locked, secs := m.CheckLockout(ip); locked {
		return http.StatusTooManyRequests, secs
	}
	if !m.VerifyCredentials(username, password) {
		if locked, secs := m.recordFailure(ip); locked {
			return http.StatusTooManyRequests, secs
		}
		return http.StatusUnauthorized, 0
	}
	m.clearFailures(ip)

	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return http.StatusInternalServerError, 0
	}
	token := hex.EncodeToString(raw)
	hash := hashToken(token)

	m.mu.Lock()
	now := m.now()
	m.pruneLocked(now)
	if len(m.sessions) >= maxActiveSessions {
		// Evict oldest session by lastSeen.
		var oldestKey [32]byte
		var oldestTime time.Time
		first := true
		for k, s := range m.sessions {
			if first || s.lastSeen.Before(oldestTime) {
				oldestKey = k
				oldestTime = s.lastSeen
				first = false
			}
		}
		delete(m.sessions, oldestKey)
	}
	m.sessions[hash] = sessionRecord{
		username:  string(m.username),
		createdAt: now,
		lastSeen:  now,
	}
	m.mu.Unlock()

	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   int(SessionAbsoluteTTL.Seconds()),
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteStrictMode,
	})
	return http.StatusOK, 0
}

// ValidateRequest returns the authenticated username and true if the request
// carries a valid, non-expired opaque session cookie.
func (m *SessionManager) ValidateRequest(r *http.Request) (string, bool) {
	if !m.enabled {
		return "", false
	}
	c, err := r.Cookie(SessionCookieName)
	if err != nil || len(c.Value) != 64 {
		return "", false
	}
	hash := hashToken(c.Value)

	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	rec, ok := m.sessions[hash]
	if !ok {
		return "", false
	}
	if now.Sub(rec.createdAt) > SessionAbsoluteTTL || now.Sub(rec.lastSeen) > SessionIdleTTL {
		delete(m.sessions, hash)
		return "", false
	}
	rec.lastSeen = now
	m.sessions[hash] = rec
	return rec.username, true
}

// Logout revokes the server-side session and clears the session cookie.
func (m *SessionManager) Logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(SessionCookieName); err == nil && c.Value != "" {
		hash := hashToken(c.Value)
		m.mu.Lock()
		delete(m.sessions, hash)
		m.mu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteStrictMode,
	})
}

// RotateCSRFCookie issues a fresh CSRF token (used after login to prevent fixation).
func RotateCSRFCookie(w http.ResponseWriter, r *http.Request) (string, error) {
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

// WriteLockout sets Retry-After and writes a 429 JSON error.
func WriteLockout(w http.ResponseWriter, retryAfter int) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
	w.WriteHeader(http.StatusTooManyRequests)
	_, _ = w.Write([]byte(`{"error":"too many failed attempts, try again later"}`))
}

// RequireSession protects API/action routes while keeping healthz, webhook,
// session/login/logout endpoints, and static SPA assets accessible.
func (m *SessionManager) RequireSession(next http.Handler) http.Handler {
	if !m.enabled {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if isPublicPath(p) {
			next.ServeHTTP(w, r)
			return
		}
		if _, ok := m.ValidateRequest(r); !ok {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"authentication required"}`))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func isPublicPath(p string) bool {
	if p == "/" || p == "/index.html" || p == "/healthz" ||
		p == "/webhooks/github-actions" ||
		p == "/api/session" || p == "/api/login" || p == "/api/logout" ||
		strings.HasPrefix(p, "/assets/") || p == "/favicon.ico" {
		return true
	}
	return false
}
