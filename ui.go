package main

import (
	"embed"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

//go:embed static
var staticFS embed.FS

// embeddedPage serves the single page built into the binary.
func embeddedPage() http.Handler {
	sub, _ := fs.Sub(staticFS, "static")
	return http.FileServer(http.FS(sub))
}

// uiDirPage serves a built single-page app from dir. A path without a file
// extension that names no file is a client-side route and gets index.html.
func uiDirPage(dir string) (http.Handler, error) {
	if _, err := os.Stat(filepath.Join(dir, "index.html")); err != nil {
		return nil, err
	}
	root := http.Dir(dir)
	files := http.FileServer(root)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := path.Clean("/" + r.URL.Path)
		switch {
		case strings.HasPrefix(name+"/", "/api/"):
			http.NotFound(w, r) // an unknown API route is not a page
		case name != "/index.html" && isFile(root, name):
			files.ServeHTTP(w, r)
		case (r.Method == http.MethodGet || r.Method == http.MethodHead) &&
			(name == "/index.html" || path.Ext(name) == ""):
			serveIndex(w, r, root)
		default:
			http.NotFound(w, r)
		}
	}), nil
}

func isFile(root http.FileSystem, name string) bool {
	f, err := root.Open(name)
	if err != nil {
		return false
	}
	defer f.Close()
	info, err := f.Stat()
	return err == nil && !info.IsDir()
}

// serveIndex sends index.html, revalidated on each load so that a new build is
// picked up.
func serveIndex(w http.ResponseWriter, r *http.Request, root http.FileSystem) {
	f, err := root.Open("/index.html")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeContent(w, r, "index.html", info.ModTime(), f)
}
