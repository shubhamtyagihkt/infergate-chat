package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.versusclub.in/arena"
)

// Ollama is a real, already running Ollama server with the test model pulled.
// Configure it with SLT_OLLAMA_URL and SLT_OLLAMA_MODEL.
type Ollama struct {
	URL   string
	Model string
}

var _ arena.LifeCycle = (*Ollama)(nil)

// Start verifies the server and the model.
func (o *Ollama) Start(ctx context.Context) error {
	o.URL = strings.TrimRight(EnvOr("SLT_OLLAMA_URL", "http://localhost:11434"), "/")
	o.Model = EnvOr("SLT_OLLAMA_MODEL", "qwen2.5:0.5b")

	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, o.URL+"/api/tags", nil)
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("ollama is not reachable at %s (start it with `ollama serve`): %w", o.URL, err)
	}
	defer res.Body.Close()
	var tags struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := json.NewDecoder(res.Body).Decode(&tags); err != nil {
		return fmt.Errorf("ollama /api/tags: %w", err)
	}
	for _, m := range tags.Models {
		if m.Name == o.Model || m.Name == o.Model+":latest" {
			return nil
		}
	}
	return fmt.Errorf("ollama has no model %q: run `ollama pull %s`", o.Model, o.Model)
}

// Stop does nothing: the server belongs to the developer or to CI.
func (o *Ollama) Stop(context.Context) error { return nil }

// Gateway is a real infergate-lite in front of Ollama, run once for the suite.
type Gateway struct {
	Binary Binary
	Ollama *Ollama

	tmp  string
	proc *Process
}

var _ arena.LifeCycle = (*Gateway)(nil)

// URL is the gateway's base URL.
func (g *Gateway) URL() string { return g.proc.URL() }

// Start builds the gateway and launches it on a free port.
func (g *Gateway) Start(ctx context.Context) error {
	if err := g.Binary.Start(ctx); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "infergate-chat-slt-gateway-*")
	if err != nil {
		return err
	}
	g.tmp = tmp
	addr, err := FreeAddr()
	if err != nil {
		return err
	}
	cfg := fmt.Sprintf("listen: %q\nlog_db: %q\nbackends:\n  ollama:\n    kind: ollama\n    base_url: %q\nmodels:\n  %q: {backend: ollama}\n",
		addr, filepath.Join(tmp, "requests.db"), g.Ollama.URL, g.Ollama.Model)
	cfgPath := filepath.Join(tmp, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte(cfg), 0o600); err != nil {
		return err
	}
	g.proc, err = g.Binary.Run(addr, "-config", cfgPath)
	return err
}

// Stop stops the gateway.
func (g *Gateway) Stop(ctx context.Context) error {
	err := g.proc.Stop()
	_ = os.RemoveAll(g.tmp)
	_ = g.Binary.Stop(ctx)
	return err
}

// EnvOr returns the environment variable key, or def if it is empty.
func EnvOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
