package slt_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"go.versusclub.in/arena"
	"go.versusclub.in/arena/pkg/arenahttp"

	"github.com/shubhamtyagihkt/infergate-chat/slt/harness"
)

func TestAgentUnavailable(t *testing.T) {
	arena.Run(t, []arena.TestCase{{
		Name:   "an orchestrator that is down is 502",
		Stubs:  []arena.Stub{chat.Launch(harness.Options{})},
		Action: func() any { return chat.Client().Post("/v1/agent/chat", "{}") },
		Assertions: []arena.Assertion{
			arenahttp.AssertStatus(502),
			arenahttp.AssertHeader("Cache-Control", "no-store"),
			arenahttp.AssertJSON("error.code", "orchestrator_unavailable"),
		},
		Cleaners: []arena.Cleaner{chat.Cleaner()},
	}})
}

// TestAgentChat runs a turn through the real orchestrator, gateway and model.
func TestAgentChat(t *testing.T) {
	if !haveOrchestrator {
		t.Skipf("no orchestrator source at %s (set SLT_ORCHESTRATOR_DIR)", orchestrator.Dir)
	}
	addr, err := harness.FreeAddr()
	if err != nil {
		t.Fatal(err)
	}
	orch, err := orchestrator.Run(addr, "-listen", addr, "-gateway", gateway.URL())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = orch.Stop() })
	// An orchestrator without the route answers 404 before reading the body.
	res, err := http.Post(orch.URL()+"/v1/agent/chat", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		t.Skip("this orchestrator checkout does not serve /v1/agent/chat yet")
	}

	body := fmt.Sprintf(`{"model":%q,"messages":[{"role":"user","content":"Say hello."}]}`, ollama.Model)
	arena.Run(t, []arena.TestCase{{
		Name:  "streams an agent reply",
		Stubs: []arena.Stub{chat.Launch(harness.Options{Gateway: gateway.URL, Orchestrator: orch.URL})},
		Action: func() any {
			return harness.Stream(chat.URL()+"/v1/agent/chat", body, 0)
		},
		Assertions: []arena.Assertion{assertStream(func(r *harness.StreamResult) error {
			n := len(r.Data)
			if r.Status != 200 || n < 2 || r.Data[n-1] != "[DONE]" {
				return fmt.Errorf("status %d with %d events: %v", r.Status, n, r.Data)
			}
			var last struct{ Type string }
			if err := json.Unmarshal([]byte(r.Data[n-2]), &last); err != nil || last.Type != "done" {
				return fmt.Errorf("last event %q, want type done", r.Data[n-2])
			}
			if got := r.Header.Get("Cache-Control"); got != "no-store" {
				return fmt.Errorf("Cache-Control = %q", got)
			}
			return nil
		})},
		Cleaners: []arena.Cleaner{chat.Cleaner()},
	}})
}
