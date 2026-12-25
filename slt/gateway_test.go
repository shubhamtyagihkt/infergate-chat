package slt_test

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"go.versusclub.in/arena"
	"go.versusclub.in/arena/pkg/arenahttp"

	"github.com/shubhamtyagihkt/infergate-chat/slt/harness"
)

func viaGateway() harness.Options { return harness.Options{Gateway: gateway.URL} }

func chatBody(stream bool, maxTokens int, prompt string) string {
	b, _ := json.Marshal(map[string]any{
		"model": ollama.Model, "stream": stream, "max_tokens": maxTokens,
		"messages": []map[string]string{{"role": "user", "content": prompt}},
	})
	return string(b)
}

func assertStream(fn func(r *harness.StreamResult) error) arena.OutputAssertion {
	return arena.OutputFunc(func(output any) error {
		r := output.(*harness.StreamResult)
		if r.Err != nil {
			return r.Err
		}
		return fn(r)
	})
}

func TestGatewayProxy(t *testing.T) {
	proxied := func(name string, action func() any, assertions ...arena.Assertion) arena.TestCase {
		return arena.TestCase{
			Name:       name,
			Stubs:      []arena.Stub{chat.Launch(viaGateway())},
			Action:     action,
			Assertions: assertions,
			Cleaners:   []arena.Cleaner{chat.Cleaner()},
		}
	}
	post := func(path, body string) func() any {
		return func() any { return chat.Client().Post(path, body) }
	}
	arena.Run(t, []arena.TestCase{
		proxied("lists the gateway's models", get("/v1/models"),
			arenahttp.AssertStatus(200),
			arenahttp.AssertHeader("Cache-Control", "no-store"),
			arenahttp.AssertJSON("data.0.id", ollama.Model)),
		proxied("completes a chat", post("/v1/chat/completions", chatBody(false, 16, "Say hello.")),
			arenahttp.AssertStatus(200),
			arenahttp.AssertJSON("object", "chat.completion"),
			arenahttp.AssertJSONExists("choices.0.message.role")),
		// No image model in CI: an unknown one shows the route reaches the gateway.
		proxied("sends image requests to the gateway", post("/v1/images/generations", `{"model":"none","prompt":"p"}`),
			arenahttp.AssertStatus(404),
			arenahttp.AssertJSON("error.code", "model_not_found")),
		proxied("streams a chat as it is generated",
			func() any {
				return harness.Stream(chat.URL()+"/v1/chat/completions", chatBody(true, 64, "Count from 1 to 30."), 0)
			},
			assertStream(func(r *harness.StreamResult) error {
				n := len(r.Data)
				if r.Status != 200 || n < 5 || r.Data[n-1] != "[DONE]" {
					return fmt.Errorf("status %d with %d events", r.Status, n)
				}
				if spread := r.At[n-1] - r.At[0]; spread < 10*time.Millisecond {
					return fmt.Errorf("all events arrived within %v: the reply was buffered", spread)
				}
				return nil
			})),
	})
}

func TestClientCancel(t *testing.T) {
	relay := &harness.Relay{Target: gateway.URL}
	if err := relay.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = relay.Stop(t.Context()) })

	arena.Run(t, []arena.TestCase{{
		Name:  "a client that leaves mid-stream drops the gateway request",
		Stubs: []arena.Stub{chat.Launch(harness.Options{Gateway: relay.URL})},
		Action: func() any {
			body := chatBody(true, 4000, "Write a very long story about a lighthouse.")
			return harness.Stream(chat.URL()+"/v1/chat/completions", body, 3)
		},
		Assertions: []arena.Assertion{
			assertStream(func(r *harness.StreamResult) error {
				if r.Status != 200 || len(r.Data) != 3 {
					return fmt.Errorf("status %d with %d events, want 200 with 3", r.Status, len(r.Data))
				}
				return nil
			}),
			arena.TryEvery(5*time.Second, 100*time.Millisecond, 3, relay.AssertIdle()),
		},
		Cleaners: []arena.Cleaner{chat.Cleaner()},
	}})
}
