package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestElasticsearchLogReader_ParsesHits(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/k8s-logs/_search" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "ApiKey test-key" {
			t.Errorf("unexpected Authorization header: %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"hits": {
				"hits": [
					{
						"_id": "es-1",
						"_source": {
							"@timestamp": "2026-12-27T10:00:00Z",
							"level": "error",
							"message": "CrashLoopBackOff",
							"kubernetes": {
								"namespace_name": "billing",
								"pod_name": "billing-api-abc"
							}
						}
					}
				]
			}
		}`))
	}))
	defer srv.Close()

	reader := NewElasticsearchLogReader(srv.URL, "k8s-logs", "test-key")
	entries, err := reader.FetchRecentErrors()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(entries))
	}
	if entries[0].Namespace != "billing" || entries[0].Pod != "billing-api-abc" || entries[0].Level != "ERROR" {
		t.Fatalf("unexpected entry: %+v", entries[0])
	}
}

func TestHTTPLLMClient_ParsesStrictDraft(t *testing.T) {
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

	client := NewHTTPLLMClient(srv.URL, "test-token", "test-model")
	draft, err := client.AnalyzeLog(LogEntry{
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

func TestHTTPLLMClient_RejectsMalformedJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"not-json"}}]}`))
	}))
	defer srv.Close()

	client := NewHTTPLLMClient(srv.URL, "", "test-model")
	if _, err := client.AnalyzeLog(LogEntry{Message: "boom"}); err == nil {
		t.Fatalf("expected error for malformed JSON content, got nil")
	}
}
