// Package web is the public tool list: a page and a status.json next to it.
// The pair can later be published to GitHub Pages as it is.
package web

import (
	_ "embed"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"cctools/internal/store"
)

//go:embed index.html
var page []byte

const statusFile = "status.json"

// Status is the whole of what the web page receives.
type Status struct {
	UpdatedAt string             `json:"updated_at"`
	Tools     []store.PublicTool `json:"tools"`
}

// Publisher writes status.json when the counts have changed.
type Publisher struct {
	Dir   string
	Fetch func() ([]store.PublicTool, error)
	Now   func() time.Time

	mu sync.Mutex
}

// Publish reports whether it wrote a new file.
func (p *Publisher) Publish() (bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	tools, err := p.Fetch()
	if err != nil {
		return false, err
	}
	path := filepath.Join(p.Dir, statusFile)
	old, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	var sent Status
	// A file that cannot be read as a status is simply written again.
	if json.Unmarshal(old, &sent) == nil && sent.UpdatedAt != "" && slices.Equal(sent.Tools, tools) {
		return false, nil
	}

	data, err := json.Marshal(Status{UpdatedAt: p.Now().Format(time.RFC3339), Tools: tools})
	if err != nil {
		return false, err
	}
	if err := os.MkdirAll(p.Dir, 0o700); err != nil {
		return false, err
	}
	if err := os.WriteFile(path+".tmp", data, 0o600); err != nil {
		return false, err
	}
	return true, os.Rename(path+".tmp", path)
}

// Handler serves the page and status.json, and nothing else from dir.
func Handler(dir string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Content-Security-Policy", "default-src 'self'; script-src 'unsafe-inline'; style-src 'unsafe-inline'")
		switch r.URL.Path {
		case "/", "/index.html":
			h.Set("Content-Type", "text/html; charset=utf-8")
			w.Write(page)
		case "/" + statusFile:
			data, err := os.ReadFile(filepath.Join(dir, statusFile))
			if err != nil {
				http.NotFound(w, r)
				return
			}
			h.Set("Content-Type", "application/json; charset=utf-8")
			w.Write(data)
		default:
			http.NotFound(w, r)
		}
	})
}
