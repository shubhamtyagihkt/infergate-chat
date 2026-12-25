package harness

import (
	"context"
	"os"
	"path/filepath"

	"go.versusclub.in/arena"
	"go.versusclub.in/arena/pkg/arenahttp"
)

// Chat is the system under test: the real infergate-chat binary, launched per
// test case with a temporary history directory.
type Chat struct {
	Binary Binary

	history string
	proc    *Process
}

var _ arena.LifeCycle = (*Chat)(nil)

// Start builds the binary.
func (c *Chat) Start(ctx context.Context) error { return c.Binary.Start(ctx) }

// Stop stops a running instance and removes the binary.
func (c *Chat) Stop(ctx context.Context) error {
	err := c.proc.Stop()
	_ = os.RemoveAll(c.history)
	_ = c.Binary.Stop(ctx)
	return err
}

// Options are the parts of an instance a test case chooses. An empty URL means
// nothing listens there. URLs are functions so they are read at launch.
type Options struct {
	Gateway      func() string
	Orchestrator func() string
	UIDir        string
}

// Launch is a Stub that starts a fresh instance with an empty history.
func (c *Chat) Launch(o Options) arena.Stub {
	return arena.StubFunc(func() error {
		dir, err := os.MkdirTemp("", "infergate-chat-slt-history-*")
		if err != nil {
			return err
		}
		c.history = dir
		return c.run(o)
	})
}

// Restart replaces the running instance, keeping its history.
func (c *Chat) Restart(o Options) error {
	if err := c.proc.Stop(); err != nil {
		return err
	}
	return c.run(o)
}

func (c *Chat) run(o Options) error {
	addr, err := FreeAddr()
	if err != nil {
		return err
	}
	// -history is always passed, so the developer's history is never touched.
	args := []string{"-listen", addr, "-history", c.history}
	for flag, url := range map[string]func() string{"-gateway": o.Gateway, "-orchestrator": o.Orchestrator} {
		target := ""
		if url != nil {
			target = url()
		} else {
			closed, err := FreeAddr()
			if err != nil {
				return err
			}
			target = "http://" + closed
		}
		args = append(args, flag, target)
	}
	if o.UIDir != "" {
		args = append(args, "-ui-dir", o.UIDir)
	}
	c.proc, err = c.Binary.Run(addr, args...)
	return err
}

// Cleaner stops the instance and removes its history.
func (c *Chat) Cleaner() arena.Cleaner {
	return arena.CleanerFunc(func() error {
		err := c.proc.Stop()
		_ = os.RemoveAll(c.history)
		return err
	})
}

// URL is the running instance's base URL.
func (c *Chat) URL() string { return c.proc.URL() }

// Client is an HTTP client for the running instance.
func (c *Chat) Client() *arenahttp.Client { return arenahttp.NewClient(c.URL()) }

// HistoryFile is a path inside the running instance's history directory.
func (c *Chat) HistoryFile(name string) string { return filepath.Join(c.history, name) }
