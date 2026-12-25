// Package harness holds the infrastructure of the infergate-chat service level
// tests: the real binaries and backends they run against.
package harness

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"go.versusclub.in/arena"
)

// Binary is a Go program built once from its source tree.
type Binary struct {
	Dir     string // module root
	Package string // e.g. "./cmd/infergate"

	tmp  string
	path string
}

var _ arena.LifeCycle = (*Binary)(nil)

// Start builds the binary.
func (b *Binary) Start(ctx context.Context) error {
	tmp, err := os.MkdirTemp("", "infergate-chat-slt-*")
	if err != nil {
		return err
	}
	b.tmp, b.path = tmp, filepath.Join(tmp, "bin")
	cmd := exec.CommandContext(ctx, "go", "build", "-o", b.path, b.Package)
	cmd.Dir = b.Dir
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("building %s in %s: %v\n%s", b.Package, b.Dir, err, out)
	}
	return nil
}

// Stop removes the binary.
func (b *Binary) Stop(context.Context) error { return os.RemoveAll(b.tmp) }

// Process is one running instance of a Binary.
type Process struct {
	Addr string

	cmd  *exec.Cmd
	logs syncBuffer
	done chan struct{}
}

// URL is the process's base URL.
func (p *Process) URL() string { return "http://" + p.Addr }

// Run starts b with args and waits until it accepts connections on addr, which
// the args must tell it to listen on.
func (b *Binary) Run(addr string, args ...string) (*Process, error) {
	p := &Process{Addr: addr, cmd: exec.Command(b.path, args...), done: make(chan struct{})}
	p.cmd.Stderr = &p.logs
	if err := p.cmd.Start(); err != nil {
		return nil, err
	}
	go func() { _ = p.cmd.Wait(); close(p.done) }()

	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case <-p.done:
			return nil, fmt.Errorf("%s exited during startup:\n%s", b.Package, p.logs.String())
		default:
		}
		if c, err := net.DialTimeout("tcp", addr, 100*time.Millisecond); err == nil {
			c.Close()
			return p, nil
		}
		time.Sleep(20 * time.Millisecond)
	}
	_ = p.Stop()
	return nil, fmt.Errorf("%s did not listen on %s within 10s:\n%s", b.Package, addr, p.logs.String())
}

// Stop interrupts the process and kills it if it does not exit. It is safe on a
// nil or stopped process.
func (p *Process) Stop() error {
	if p == nil {
		return nil
	}
	select {
	case <-p.done:
		return nil
	default:
	}
	_ = p.cmd.Process.Signal(syscall.SIGINT)
	select {
	case <-p.done:
	case <-time.After(15 * time.Second):
		_ = p.cmd.Process.Kill()
		<-p.done
		return errors.New("process did not exit within 15s and was killed")
	}
	return nil
}

// FreeAddr returns a loopback address that nothing listens on.
func FreeAddr() (string, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	defer l.Close()
	return l.Addr().String(), nil
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}
