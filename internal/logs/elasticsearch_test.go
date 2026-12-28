package logs

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestElasticsearchReader_ParsesHits(t *testing.T) {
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

	reader := NewElasticsearchReader(srv.URL, "k8s-logs", "test-key")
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
