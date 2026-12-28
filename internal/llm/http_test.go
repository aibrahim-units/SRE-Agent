package llm

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"sre-agent/internal/domain"
)

func TestHTTPClient_ParsesStrictDraft(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer test-token" {
			t.Errorf("unexpected Authorization header: %q", got)
		}
		resp := map[string]any{
			"choices": []map[string]any{
				{
					"message": map[string]string{
						"role":    "assistant",
						"content": `{"suggestion":"Restart worker","command":"kubectl -n orders rollout restart deploy/orders-worker","risk":"low"}`,
					},
				},
			},
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	client := NewHTTPClient(srv.URL, "test-token", "test-model")
	draft, err := client.AnalyzeLog(domain.LogEntry{
		Namespace: "orders",
		Pod:       "orders-worker-1",
		Level:     "ERROR",
		Message:   "connection refused",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if draft.Risk != "low" || draft.Command != "kubectl -n orders rollout restart deploy/orders-worker" {
		t.Fatalf("unexpected draft: %+v", draft)
	}
}

func TestHTTPClient_RejectsMalformedJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"not-json"}}]}`))
	}))
	defer srv.Close()

	client := NewHTTPClient(srv.URL, "", "test-model")
	if _, err := client.AnalyzeLog(domain.LogEntry{Message: "boom"}); err == nil {
		t.Fatalf("expected error for malformed JSON content, got nil")
	}
}
