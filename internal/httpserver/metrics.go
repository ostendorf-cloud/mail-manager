// SPDX-License-Identifier: Elastic-2.0

package httpserver

import "net/http"

// NewMetricsServer builds the server of the metrics port, which serves handler under /metrics.
func NewMetricsServer(addr string, handler http.Handler) *http.Server {
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", handler)
	return NewServer(addr, mux)
}
