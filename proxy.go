package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
)

// newProxy forwards requests to target. Cancelling the client request cancels
// the upstream one.
func newProxy(target *url.URL) *httputil.ReverseProxy {
	rp := httputil.NewSingleHostReverseProxy(target)
	rp.FlushInterval = -1 // stream SSE chunks as they arrive
	return rp
}

// newAgentProxy is newProxy for the orchestrator. Failures to reach it are
// reported in the error shape of the /v1/agent contract.
func newAgentProxy(target *url.URL) http.Handler {
	rp := newProxy(target)
	// noStore has already set Cache-Control; do not append a second value.
	rp.ModifyResponse = func(res *http.Response) error {
		res.Header.Del("Cache-Control")
		return nil
	}
	rp.ErrorHandler = func(w http.ResponseWriter, _ *http.Request, err error) {
		if !errors.Is(err, context.Canceled) {
			log.Printf("orchestrator: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadGateway)
		json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{
			"message": "the orchestrator is unavailable", "code": "orchestrator_unavailable",
		}})
	}
	return rp
}
