package main

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// newAgentServer serves newHandler with the given stand-in orchestrator and a
// gateway that answers "gateway" to everything.
func newAgentServer(t *testing.T, orchestrator *url.URL) *httptest.Server {
	t.Helper()
	gw := upstream(t, func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "gateway") })
	srv := httptest.NewServer(newHandler(store{dir: t.TempDir()}, gw, orchestrator, embeddedPage()))
	t.Cleanup(srv.Close)
	return srv
}

func TestAgentRouting(t *testing.T) {
	srv := newAgentServer(t, upstream(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		w.Header().Set("Cache-Control", "no-cache")
		w.WriteHeader(http.StatusBadRequest)
		io.WriteString(w, r.Method+" "+r.URL.Path+" "+string(b))
	}))

	// Request, status and body pass through unchanged.
	res, body := do(t, "POST", srv.URL+"/v1/agent/chat", `{"model":"m"}`)
	want(t, res, 400)
	if body != `POST /v1/agent/chat {"model":"m"}` {
		t.Errorf("orchestrator saw %q", body)
	}
	if got := res.Header.Values("Cache-Control"); len(got) != 1 || got[0] != "no-store" {
		t.Errorf("Cache-Control = %q, want only no-store", got)
	}

	for _, p := range []string{"/v1/models", "/v1/chat/completions", "/v1/images/generations", "/v1/agents"} {
		if _, body := do(t, "GET", srv.URL+p, ""); body != "gateway" {
			t.Errorf("%s was not sent to the gateway: %q", p, body)
		}
	}
}

func TestAgentStreamAndCancel(t *testing.T) {
	cancelled := make(chan struct{})
	srv := newAgentServer(t, upstream(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "data: {\"type\":\"delta\"}\n\n")
		w.(http.Flusher).Flush()
		<-r.Context().Done() // never finishes by itself
		close(cancelled)
	}))

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "POST", srv.URL+"/v1/agent/chat", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	// The first event arrives while the orchestrator is still responding.
	line, err := bufio.NewReader(res.Body).ReadString('\n')
	if err != nil || !strings.HasPrefix(line, "data:") {
		t.Fatalf("first line %q, err %v", line, err)
	}
	cancel()
	select {
	case <-cancelled:
	case <-time.After(5 * time.Second):
		t.Fatal("the orchestrator request was not cancelled")
	}
}

func TestAgentUnavailable(t *testing.T) {
	down := httptest.NewServer(http.NotFoundHandler())
	u, err := url.Parse(down.URL)
	if err != nil {
		t.Fatal(err)
	}
	down.Close()
	res, body := do(t, "POST", newAgentServer(t, u).URL+"/v1/agent/chat", "{}")
	want(t, res, 502)
	if res.Header.Get("Content-Type") != "application/json" || !strings.Contains(body, `"code":"orchestrator_unavailable"`) {
		t.Errorf("body %q, headers %v", body, res.Header)
	}
}
