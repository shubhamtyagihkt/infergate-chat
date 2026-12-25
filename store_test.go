package main

import (
	"errors"
	"io/fs"
	"os"
	"testing"
	"time"
)

func TestStorePutGet(t *testing.T) {
	st := store{dir: t.TempDir()}
	seed := int64(0)
	in := chat{ID: "a1", Title: "t", Model: "m", System: "s", Messages: []message{
		{Role: "user", Content: "hi"},
		{Role: "assistant", Image: "/x.png", Prompt: "p", Seed: &seed, Reasoning: "r"},
	}}
	if err := st.put(in); err != nil {
		t.Fatal(err)
	}
	out, err := st.get("a1")
	if err != nil {
		t.Fatal(err)
	}
	if out.Title != "t" || out.System != "s" || len(out.Messages) != 2 {
		t.Fatalf("got %+v", out)
	}
	// A seed of 0 is a real seed and must survive the round trip.
	if s := out.Messages[1].Seed; s == nil || *s != 0 {
		t.Fatalf("seed = %v, want 0", s)
	}
	info, err := os.Stat(st.path("a1"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v, want 0600", info.Mode().Perm())
	}
}

func TestStoreGetMissing(t *testing.T) {
	if _, err := (store{dir: t.TempDir()}).get("none"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("err = %v, want not exist", err)
	}
}

func TestStoreList(t *testing.T) {
	st := store{dir: t.TempDir()}
	now := time.Now()
	for i, id := range []string{"old", "new"} {
		c := chat{ID: id, UpdatedAt: now.Add(time.Duration(i) * time.Hour), Messages: []message{{Role: "user"}}}
		if err := st.put(c); err != nil {
			t.Fatal(err)
		}
	}
	// Files that are not chats are skipped.
	if err := os.WriteFile(st.path("broken"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(st.imageDir("old"), 0o700); err != nil {
		t.Fatal(err)
	}
	cs, err := st.list()
	if err != nil {
		t.Fatal(err)
	}
	if len(cs) != 2 || cs[0].ID != "new" || cs[1].ID != "old" {
		t.Fatalf("got %+v, want new then old", cs)
	}
	if cs[0].Messages != nil {
		t.Error("list should return summaries without messages")
	}
}
