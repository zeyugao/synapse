package server

import (
	"fmt"
	"net/http"
	"strings"
)

// handleMetrics exposes the server's load in the Prometheus text format.
//
// Routers that balance across vLLM engines (e.g. vLLM production-stack)
// scrape /metrics on every backend and parse it as Prometheus text. Without
// this endpoint the request falls through to the HTML index page, the scrape
// fails on every interval, and the router routes to Synapse blind.
//
// The vLLM-compatible gauges report Synapse as one engine: requests that have
// been forwarded to a client and have not finished yet count as running.
// Synapse does not queue requests itself, so waiting is always 0; queueing
// inside the upstream engines is not visible here.
//
// The endpoint is unauthenticated, like vLLM's own /metrics, so it only
// exposes aggregate counts — no model names, client IDs or groups.
func (s *Server) handleMetrics(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	s.mu.RLock()
	clients := len(s.clients)
	var running int64
	for _, c := range s.clients {
		running += c.loadActive()
	}
	models := 0
	for _, byModel := range s.modelClients {
		models += len(byModel)
	}
	s.mu.RUnlock()

	var b strings.Builder
	gauge := func(name, help string, value int64) {
		fmt.Fprintf(&b, "# HELP %s %s\n# TYPE %s gauge\n%s %d\n", name, help, name, name, value)
	}
	gauge("vllm:num_requests_running", "Requests forwarded to a client and not yet finished.", running)
	gauge("vllm:num_requests_waiting", "Requests queued in Synapse (always 0: Synapse does not queue).", 0)
	gauge("synapse_clients_connected", "Clients currently connected over WebSocket.", int64(clients))
	gauge("synapse_requests_in_flight", "Requests forwarded to a client and not yet finished.", running)
	gauge("synapse_models_registered", "Distinct (group, model) pairs served by at least one client.", int64(models))

	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write([]byte(b.String()))
}
