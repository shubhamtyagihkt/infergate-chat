package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestUIDir(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{"index.html": "INDEX", "assets/app.js": "JS"} {
		p := filepath.Join(dir, "dist", name)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "outside.txt"), []byte("SECRET"), 0o600); err != nil {
		t.Fatal(err)
	}
	page, err := uiDirPage(filepath.Join(dir, "dist"))
	if err != nil {
		t.Fatal(err)
	}
	u := upstream(t, http.NotFound)
	srv := httptest.NewServer(newHandler(store{dir: t.TempDir()}, u, u, page))
	t.Cleanup(srv.Close)

	for _, c := range []struct {
		method, path string
		status       int
		body         string // checked when status is 200
	}{
		{"GET", "/", 200, "INDEX"},
		{"GET", "/index.html", 200, "INDEX"},
		{"GET", "/c/abc123", 200, "INDEX"},
		{"GET", "/assets", 200, "INDEX"}, // no directory listing
		{"GET", "/assets/app.js", 200, "JS"},
		{"GET", "/assets/old.js", 404, ""},
		{"GET", "/..%2foutside.txt", 404, ""},
		{"GET", "/api/nope", 404, ""},
		{"POST", "/c/abc123", 404, ""},
		{"GET", "/api/chats", 200, "[]\n"},
	} {
		res, body := do(t, c.method, srv.URL+c.path, "")
		if res.StatusCode != c.status || c.status == 200 && body != c.body {
			t.Errorf("%s %s = %d %q, want %d %q", c.method, c.path, res.StatusCode, body, c.status, c.body)
		}
	}
	res, _ := do(t, "GET", srv.URL+"/c/abc123", "")
	if got := res.Header.Get("Cache-Control"); got != "no-cache" {
		t.Errorf("index Cache-Control = %q, want no-cache", got)
	}
}

func TestUIDirNeedsIndex(t *testing.T) {
	if _, err := uiDirPage(t.TempDir()); err == nil {
		t.Error("a directory without index.html was accepted")
	}
}
