package main

import (
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

//go:embed static
var staticFS embed.FS

// newHandler serves the page and the history API, and proxies /v1/agent/ to
// orchestrator and the rest of /v1/ to gateway.
func newHandler(st store, gateway, orchestrator *url.URL) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/v1/", noStore(newProxy(gateway)))
	mux.Handle("/v1/agent/", noStore(newAgentProxy(orchestrator)))
	mux.Handle("/api/chats", noStore(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		cs, err := st.list()
		writeJSON(w, cs, err)
	})))
	mux.Handle("/api/chats/", noStore(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimPrefix(r.URL.Path, "/api/chats/")
		if !idRe.MatchString(id) {
			http.Error(w, "bad id", http.StatusBadRequest)
			return
		}
		switch r.Method {
		case http.MethodGet:
			c, err := st.get(id)
			if errors.Is(err, fs.ErrNotExist) {
				http.NotFound(w, r)
				return
			}
			writeJSON(w, c, err)
		case http.MethodPut:
			var c chat
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<20)).Decode(&c); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			c.ID, c.UpdatedAt = id, time.Now().UTC()
			if err := st.put(c); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		case http.MethodDelete:
			if err := os.Remove(st.path(id)); err != nil && !errors.Is(err, fs.ErrNotExist) {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			if err := os.RemoveAll(st.imageDir(id)); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	})))
	mux.Handle("GET /api/chats/{id}/images/{name}", noStore(http.HandlerFunc(st.image)))
	mux.Handle("PUT /api/chats/{id}/images/{name}", noStore(http.HandlerFunc(st.image)))
	sub, _ := fs.Sub(staticFS, "static")
	mux.Handle("/", http.FileServer(http.FS(sub)))

	return mux
}

// noStore keeps browsers and intermediaries from caching any chat content.
func noStore(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		h.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, v any, err error) {
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}
