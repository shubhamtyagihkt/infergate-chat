package main

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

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
