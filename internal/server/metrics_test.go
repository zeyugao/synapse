package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandleMetricsReportsAggregateLoad(t *testing.T) {
	srv := &Server{
		clients: map[string]*Client{
			"a": {id: "client-a", groupName: "default", activeRequests: 3},
			"b": {id: "client-b", groupName: "default", activeRequests: 2},
		},
		modelClients: map[string]map[string][]string{
			"default": {"secret-model": {"a", "b"}, "other": {"b"}},
		},
	}

	rec := httptest.NewRecorder()
	srv.handleMetrics(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
		t.Fatalf("Content-Type = %q, want Prometheus text", ct)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"\nvllm:num_requests_running 5\n",
		"\nvllm:num_requests_waiting 0\n",
		"\nsynapse_clients_connected 2\n",
		"\nsynapse_requests_in_flight 5\n",
		"\nsynapse_models_registered 2\n",
		"# TYPE vllm:num_requests_running gauge\n",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("metrics missing %q\n%s", want, body)
		}
	}
	// Unauthenticated endpoint: must not leak model names or client IDs.
	for _, secret := range []string{"secret-model", "client-a", "default"} {
		if strings.Contains(body, secret) {
			t.Errorf("metrics leak %q\n%s", secret, body)
		}
	}
	// Every non-comment line must be "<name> <value>" so Prometheus parsers accept it.
	for _, line := range strings.Split(strings.TrimSpace(body), "\n") {
		if strings.HasPrefix(line, "#") {
			continue
		}
		if f := strings.Fields(line); len(f) != 2 {
			t.Errorf("malformed sample line %q", line)
		}
	}
}

func TestHandleMetricsEmptyServer(t *testing.T) {
	srv := &Server{clients: map[string]*Client{}, modelClients: map[string]map[string][]string{}}
	rec := httptest.NewRecorder()
	srv.handleMetrics(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if !strings.Contains(rec.Body.String(), "\nvllm:num_requests_running 0\n") {
		t.Fatalf("unexpected body:\n%s", rec.Body.String())
	}
}

func TestHandleMetricsRejectsPost(t *testing.T) {
	srv := &Server{clients: map[string]*Client{}, modelClients: map[string]map[string][]string{}}
	rec := httptest.NewRecorder()
	srv.handleMetrics(rec, httptest.NewRequest(http.MethodPost, "/metrics", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", rec.Code)
	}
}
