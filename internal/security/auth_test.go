package security

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSessionManager_AuthFlowAndLogout(t *testing.T) {
	sm := NewSessionManager("admin", "s3cr3t-pass")

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/login", nil)
	req.RemoteAddr = "10.0.0.1:1234"
	req.Header.Set("X-Forwarded-Proto", "https")

	if status, _ := sm.Authenticate(rec, req, "admin", "wrong"); status != http.StatusUnauthorized {
		t.Fatalf("expected 401 for wrong password, got %d", status)
	}

	recOK := httptest.NewRecorder()
	if status, _ := sm.Authenticate(recOK, req, "admin", "s3cr3t-pass"); status != http.StatusOK {
		t.Fatalf("expected 200 for valid creds, got %d", status)
	}
	cookies := recOK.Result().Cookies()
	if len(cookies) == 0 || cookies[0].Name != SessionCookieName || !cookies[0].HttpOnly || !cookies[0].Secure {
		t.Fatalf("expected hardened HttpOnly+Secure session cookie, got %+v", cookies)
	}

	checkReq := httptest.NewRequest(http.MethodGet, "/api/recommendations", nil)
	checkReq.AddCookie(cookies[0])
	if user, ok := sm.ValidateRequest(checkReq); !ok || user != "admin" {
		t.Fatalf("expected valid session for admin, got user=%q ok=%v", user, ok)
	}

	// Idle expiration
	sm.now = func() time.Time { return time.Now().Add(SessionIdleTTL + time.Minute) }
	if _, ok := sm.ValidateRequest(checkReq); ok {
		t.Fatalf("expected idle session to expire")
	}

	// Reset clock, issue new session, then logout
	sm.now = time.Now
	rec2 := httptest.NewRecorder()
	if status, _ := sm.Authenticate(rec2, req, "admin", "s3cr3t-pass"); status != http.StatusOK {
		t.Fatalf("expected 200, got %d", status)
	}
	c2 := rec2.Result().Cookies()[0]
	logoutReq := httptest.NewRequest(http.MethodPost, "/api/logout", nil)
	logoutReq.AddCookie(c2)
	sm.Logout(httptest.NewRecorder(), logoutReq)
	if _, ok := sm.ValidateRequest(logoutReq); ok {
		t.Fatalf("expected logged-out session to be invalid")
	}
}

func TestSessionManager_BruteForceLockout(t *testing.T) {
	sm := NewSessionManager("admin", "correct")
	req := httptest.NewRequest(http.MethodPost, "/api/login", nil)
	req.RemoteAddr = "203.0.113.5:5555"

	for i := 0; i < maxFailedAttempts-1; i++ {
		if status, _ := sm.Authenticate(httptest.NewRecorder(), req, "admin", "bad"); status != http.StatusUnauthorized {
			t.Fatalf("attempt %d: expected 401, got %d", i+1, status)
		}
	}
	if status, retry := sm.Authenticate(httptest.NewRecorder(), req, "admin", "bad"); status != http.StatusTooManyRequests || retry <= 0 {
		t.Fatalf("expected 429 lockout with positive Retry-After, got status=%d retry=%d", status, retry)
	}
	// Even correct password is blocked while locked out.
	if status, _ := sm.Authenticate(httptest.NewRecorder(), req, "admin", "correct"); status != http.StatusTooManyRequests {
		t.Fatalf("expected locked-out IP to receive 429 even with correct password, got %d", status)
	}
}

func TestSessionManager_RequireSession(t *testing.T) {
	sm := NewSessionManager("admin", "correct")
	h := sm.RequireSession(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// Public paths stay accessible
	for _, p := range []string{"/healthz", "/webhooks/github-actions", "/api/session", "/api/login", "/", "/assets/app.js"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("expected public path %s to pass, got %d", p, rec.Code)
		}
	}

	// Protected API paths return 401
	for _, p := range []string{"/api/logs", "/api/recommendations", "/api/mode"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected protected path %s to return 401, got %d", p, rec.Code)
		}
	}
}
