package llm

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHTTPSafetyGuard_RedactsBeforeSending(t *testing.T) {
	var seenBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		seenBody = string(b)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]string{"role": "assistant", "content": `{"safe":true,"reason":"normal error log"}`}},
			},
		})
	}))
	defer srv.Close()

	g := NewHTTPSafetyGuard(srv.URL, "nvapi-testkey", "nvidia/llama-3.1-nemotron-safety-guard-8b-v3")
	safe, reason, err := g.Check("OOMKilled with token nvapi-supersecretkey1234567890")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !safe || reason != "normal error log" {
		t.Fatalf("unexpected verdict: safe=%v reason=%q", safe, reason)
	}
	if strings.Contains(seenBody, "supersecretkey1234567890") {
		t.Fatalf("secret leaked into guard request body: %s", seenBody)
	}
}

func TestHTTPSafetyGuard_FailClosed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "rate limited", http.StatusTooManyRequests)
	}))
	defer srv.Close()

	g := NewHTTPSafetyGuard(srv.URL, "nvapi-testkey", "nvidia/llama-3.1-nemotron-safety-guard-8b-v3")
	safe, _, err := g.Check("some log")
	if err == nil || safe {
		t.Fatalf("expected fail-closed error, got safe=%v err=%v", safe, err)
	}
}

func TestParseGuardVerdict(t *testing.T) {
	cases := []struct {
		raw     string
		want    bool
		wantErr bool
	}{
		{`{"safe":true,"reason":"ok"}`, true, false},
		{`{"safe":false,"reason":"prompt injection"}`, false, false},
		{"```json\n{\"safe\":false,\"reason\":\"jailbreak\"}\n```", false, false},
		{`{"User Safety":"safe"}`, true, false},
		{`{"User Safety":"unsafe"}`, false, false},
		{"unsafe\nS1", false, false},
		{"safe", true, false},
		{"maybe", false, true},
	}
	for _, tc := range cases {
		got, _, err := parseGuardVerdict(tc.raw)
		if (err != nil) != tc.wantErr {
			t.Fatalf("parseGuardVerdict(%q) err=%v wantErr=%v", tc.raw, err, tc.wantErr)
		}
		if got != tc.want {
			t.Fatalf("parseGuardVerdict(%q) = %v, want %v", tc.raw, got, tc.want)
		}
	}
}
