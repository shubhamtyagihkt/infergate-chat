package slt_test

import (
	"os"
	"path/filepath"
	"testing"

	"go.versusclub.in/arena"
	"go.versusclub.in/arena/pkg/arenahttp"

	"github.com/shubhamtyagihkt/infergate-chat/slt/harness"
)

func TestPage(t *testing.T) {
	dist := t.TempDir()
	if err := os.WriteFile(filepath.Join(dist, "index.html"), []byte("<title>built ui</title>"), 0o600); err != nil {
		t.Fatal(err)
	}
	page := func(name string, o harness.Options, path string, assertions ...arena.Assertion) arena.TestCase {
		return arena.TestCase{
			Name:       name,
			Stubs:      []arena.Stub{chat.Launch(o)},
			Action:     get(path),
			Assertions: assertions,
			Cleaners:   []arena.Cleaner{chat.Cleaner()},
		}
	}
	arena.Run(t, []arena.TestCase{
		page("the embedded page is served by default", harness.Options{}, "/",
			arenahttp.AssertStatus(200), arenahttp.AssertBodyContains("<title>infergate chat</title>")),
		page("-ui-dir serves the built UI", harness.Options{UIDir: dist}, "/",
			arenahttp.AssertStatus(200), arenahttp.AssertBodyContains("built ui")),
		page("a client-side route gets index.html", harness.Options{UIDir: dist}, "/c/abc",
			arenahttp.AssertStatus(200), arenahttp.AssertBodyContains("built ui")),
		page("a missing asset is 404", harness.Options{UIDir: dist}, "/assets/none.js",
			arenahttp.AssertStatus(404)),
	})
}
