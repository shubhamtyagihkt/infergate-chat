package harness

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/url"
	"sync"
	"sync/atomic"

	"go.versusclub.in/arena"
)

// Relay is a transparent TCP relay in front of a real backend. It only counts
// open connections, so tests can see when the client of the backend drops one.
type Relay struct {
	Target func() string // backend base URL, read when the relay starts

	ln     net.Listener
	target string
	active atomic.Int64
	wg     sync.WaitGroup
}

var _ arena.LifeCycle = (*Relay)(nil)

// Start listens on a free loopback port.
func (r *Relay) Start(context.Context) error {
	u, err := url.Parse(r.Target())
	if err != nil {
		return err
	}
	r.target = u.Host
	if r.ln, err = net.Listen("tcp", "127.0.0.1:0"); err != nil {
		return err
	}
	r.wg.Add(1)
	go r.accept()
	return nil
}

// Stop closes the listener and waits for the connections to end.
func (r *Relay) Stop(context.Context) error {
	err := r.ln.Close()
	r.wg.Wait()
	return err
}

// URL is the base URL to use instead of the backend's.
func (r *Relay) URL() string { return "http://" + r.ln.Addr().String() }

func (r *Relay) accept() {
	defer r.wg.Done()
	for {
		front, err := r.ln.Accept()
		if err != nil {
			return
		}
		back, err := net.Dial("tcp", r.target)
		if err != nil {
			front.Close()
			continue
		}
		r.active.Add(1)
		r.wg.Add(1)
		go func() {
			defer r.wg.Done()
			defer r.active.Add(-1)
			done := make(chan struct{}, 2)
			go func() { _, _ = io.Copy(back, front); done <- struct{}{} }()
			go func() { _, _ = io.Copy(front, back); done <- struct{}{} }()
			<-done // either side closing ends the connection
			front.Close()
			back.Close()
			<-done
		}()
	}
}

// AssertIdle asserts that no connection to the backend is open.
func (r *Relay) AssertIdle() arena.Assertion {
	return arena.AssertionFunc(func() error {
		if n := r.active.Load(); n != 0 {
			return fmt.Errorf("%d backend connection(s) still open", n)
		}
		return nil
	})
}
