// infergate-chat is a very small chat UI for an OpenAI-compatible gateway
// such as infergate-lite. It serves one HTML page, reverse-proxies /v1/* to the
// gateway (so the browser needs no CORS setup) and stores saved conversations
// as one JSON file each in a history directory, with their generated images in
// a directory beside it.
//
// Incognito chats are never sent to the history API: they live only in the
// page's memory and vanish when the tab closes.
package main

import (
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"io/fs"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

//go:embed static
var staticFS embed.FS

var idRe = regexp.MustCompile(`^[a-z0-9-]{1,64}$`)

type message struct {
	Role      string `json:"role"`
	Content   string `json:"content"`
	Reasoning string `json:"reasoning,omitempty"`
	Image     string `json:"image,omitempty"`  // URL of a generated image
	Prompt    string `json:"prompt,omitempty"` // full prompt the image was made from
	Seed      *int64 `json:"seed,omitempty"`
}

type chat struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Model     string    `json:"model"`
	System    string    `json:"system,omitempty"`
	UpdatedAt time.Time `json:"updated_at"`
	Messages  []message `json:"messages"`
}

type store struct{ dir string }

func (s store) path(id string) string { return filepath.Join(s.dir, id+".json") }

func (s store) imageDir(id string) string { return filepath.Join(s.dir, id+".images") }

// image serves and saves the PNGs generated in a chat.
func (s store) image(w http.ResponseWriter, r *http.Request) {
	id, name := r.PathValue("id"), r.PathValue("name")
	if !idRe.MatchString(id) || !idRe.MatchString(strings.TrimSuffix(name, ".png")) || !strings.HasSuffix(name, ".png") {
		http.Error(w, "bad id", http.StatusBadRequest)
		return
	}
	file := filepath.Join(s.imageDir(id), name)
	if r.Method == http.MethodGet {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		http.ServeFile(w, r, file)
		return
	}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 32<<20))
	if err != nil || http.DetectContentType(b) != "image/png" {
		http.Error(w, "want a PNG of at most 32 MiB", http.StatusBadRequest)
		return
	}
	if err = os.MkdirAll(s.imageDir(id), 0o700); err == nil {
		err = os.WriteFile(file, b, 0o600)
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s store) list() ([]chat, error) {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return nil, err
	}
	out := []chat{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		c, err := s.get(strings.TrimSuffix(e.Name(), ".json"))
		if err == nil {
			c.Messages = nil // summaries only
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	return out, nil
}

func (s store) get(id string) (chat, error) {
	var c chat
	b, err := os.ReadFile(s.path(id))
	if err != nil {
		return c, err
	}
	return c, json.Unmarshal(b, &c)
}

func (s store) put(c chat) error {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path(c.ID) + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path(c.ID))
}

func main() {
	listen := flag.String("listen", "127.0.0.1:3000", "address to serve the UI on")
	gateway := flag.String("gateway", "http://localhost:8080", "base URL of the OpenAI-compatible gateway")
	hist := flag.String("history", "", "history directory (default ~/.infergate-chat/history)")
	flag.Parse()

	dir := *hist
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			log.Fatal(err)
		}
		dir = filepath.Join(home, ".infergate-chat", "history")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		log.Fatal(err)
	}
	st := store{dir: dir}

	target, err := url.Parse(*gateway)
	if err != nil {
		log.Fatal(err)
	}
	rp := httputil.NewSingleHostReverseProxy(target)
	rp.FlushInterval = -1 // stream SSE chunks as they arrive

	mux := http.NewServeMux()
	mux.Handle("/v1/", noStore(rp))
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

	log.Printf("infergate-chat: http://%s  gateway=%s  history=%s", *listen, *gateway, dir)
	log.Fatal(http.ListenAndServe(*listen, mux))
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
