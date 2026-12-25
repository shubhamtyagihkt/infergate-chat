package slt_test

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"testing"

	"go.versusclub.in/arena"
	"go.versusclub.in/arena/pkg/arenahttp"

	"github.com/shubhamtyagihkt/infergate-chat/slt/harness"
)

const png = "\x89PNG\r\n\x1a\nnot-really-pixels"

func get(path string) func() any {
	return func() any { return chat.Client().Get(path) }
}

// stored asserts that the history file name exists with mode perm.
func stored(name string, perm fs.FileMode) arena.Assertion {
	return arena.AssertionFunc(func() error {
		info, err := os.Stat(chat.HistoryFile(name))
		if err != nil {
			return err
		}
		if info.Mode().Perm() != perm {
			return fmt.Errorf("%s has mode %v, want %v", name, info.Mode().Perm(), perm)
		}
		return nil
	})
}

func gone(names ...string) arena.Assertion {
	return arena.AssertionFunc(func() error {
		for _, name := range names {
			if _, err := os.Stat(chat.HistoryFile(name)); !errors.Is(err, fs.ErrNotExist) {
				return fmt.Errorf("%s still exists (%v)", name, err)
			}
		}
		return nil
	})
}

func saveChatWithImage() arena.Stub {
	return arena.StubFunc(func() error {
		c := chat.Client()
		for _, res := range []*arenahttp.Response{
			c.Put("/api/chats/abc", `{"title":"hello","model":"m","messages":[{"role":"user","content":"hi"},{"role":"assistant","content":"","image":"/api/chats/abc/images/pic.png","prompt":"p","seed":7}]}`),
			c.Put("/api/chats/abc/images/pic.png", png),
		} {
			if res.Err != nil || res.Status != 204 {
				return fmt.Errorf("%s: status %d, err %v", res, res.Status, res.Err)
			}
		}
		return nil
	})
}

func TestHistory(t *testing.T) {
	var none harness.Options
	with := func(name string, tc arena.TestCase) arena.TestCase {
		tc.Name = name
		tc.Stubs = []arena.Stub{chat.Launch(none), saveChatWithImage()}
		tc.Cleaners = []arena.Cleaner{chat.Cleaner()}
		return tc
	}
	arena.Run(t, []arena.TestCase{
		with("a saved chat and its image are private files", arena.TestCase{
			Action: get("/api/chats/abc"),
			Assertions: []arena.Assertion{
				arenahttp.AssertStatus(200),
				arenahttp.AssertHeader("Cache-Control", "no-store"),
				arenahttp.AssertJSON("messages.1.seed", 7),
				stored("abc.json", 0o600),
				stored("abc.images", 0o700),
				stored("abc.images/pic.png", 0o600),
			},
		}),
		with("chats and images survive a restart", arena.TestCase{
			Action: func() any {
				if err := chat.Restart(none); err != nil {
					t.Fatal(err)
				}
				return chat.Client().Get("/api/chats/abc/images/pic.png")
			},
			Assertions: []arena.Assertion{
				arenahttp.AssertStatus(200),
				arenahttp.AssertHeader("Content-Type", "image/png"),
				arenahttp.AssertBodyContains("not-really-pixels"),
			},
		}),
		with("the list has summaries without messages", arena.TestCase{
			Action: get("/api/chats"),
			Assertions: []arena.Assertion{
				arenahttp.AssertStatus(200),
				arenahttp.AssertJSON("0.title", "hello"),
				arenahttp.AssertJSON("0.messages", nil),
			},
		}),
		with("deleting a chat removes its files", arena.TestCase{
			Action:     func() any { return chat.Client().Delete("/api/chats/abc") },
			Assertions: []arena.Assertion{arenahttp.AssertStatus(204), gone("abc.json", "abc.images")},
		}),
		with("a bad id is rejected", arena.TestCase{
			Action:     get("/api/chats/NOPE"),
			Assertions: []arena.Assertion{arenahttp.AssertStatus(400)},
		}),
	})
}
