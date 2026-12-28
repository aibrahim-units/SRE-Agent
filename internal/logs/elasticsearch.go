package logs

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"sre-agent/internal/domain"
)

// ElasticsearchReader fetches recent ERROR/WARN logs from an EFK Elasticsearch endpoint.
type ElasticsearchReader struct {
	BaseURL string
	Index   string
	APIKey  string
	Client  *http.Client
}

// NewElasticsearchReader creates a reader with a sensible default index and timeout.
func NewElasticsearchReader(baseURL, index, apiKey string) *ElasticsearchReader {
	if strings.TrimSpace(index) == "" {
		index = "logs-*"
	}
	return &ElasticsearchReader{
		BaseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		Index:   strings.TrimSpace(index),
		APIKey:  strings.TrimSpace(apiKey),
		Client:  &http.Client{Timeout: 5 * time.Second},
	}
}

type esSearchResponse struct {
	Hits struct {
		Hits []struct {
			ID     string `json:"_id"`
			Source struct {
				Timestamp  string `json:"@timestamp"`
				Level      string `json:"level"`
				Message    string `json:"message"`
				Kubernetes struct {
					Namespace string `json:"namespace_name"`
					Pod       string `json:"pod_name"`
				} `json:"kubernetes"`
			} `json:"_source"`
		} `json:"hits"`
	} `json:"hits"`
}

func (e *ElasticsearchReader) FetchRecentErrors() ([]domain.LogEntry, error) {
	query := map[string]any{
		"size": 20,
		"sort": []map[string]string{{"@timestamp": "desc"}},
		"query": map[string]any{
			"terms": map[string]any{
				"level": []string{"ERROR", "WARN", "error", "warn"},
			},
		},
	}

	body, err := json.Marshal(query)
	if err != nil {
		return nil, fmt.Errorf("marshal es query: %w", err)
	}

	endpoint := fmt.Sprintf("%s/%s/_search", e.BaseURL, e.Index)
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create es request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if e.APIKey != "" {
		req.Header.Set("Authorization", "ApiKey "+e.APIKey)
	}

	client := e.Client
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("es request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("es returned HTTP %d", resp.StatusCode)
	}

	var parsed esSearchResponse
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("decode es response: %w", err)
	}

	entries := make([]domain.LogEntry, 0, len(parsed.Hits.Hits))
	for _, hit := range parsed.Hits.Hits {
		ts, parseErr := time.Parse(time.RFC3339, hit.Source.Timestamp)
		if parseErr != nil {
			ts = time.Now().UTC()
		}
		entries = append(entries, domain.LogEntry{
			ID:        hit.ID,
			Timestamp: ts,
			Namespace: hit.Source.Kubernetes.Namespace,
			Pod:       hit.Source.Kubernetes.Pod,
			Level:     strings.ToUpper(hit.Source.Level),
			Message:   hit.Source.Message,
		})
	}
	return entries, nil
}
