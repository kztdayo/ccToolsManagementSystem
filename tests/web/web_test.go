package web_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cctools/internal/store"
	. "cctools/internal/web"
)

func TestPublishWritesOnlyWhenTheCountsChange(t *testing.T) {
	dir := t.TempDir()
	tools := []store.PublicTool{{Name: "電動ドライバー", Available: 3, Total: 5}}
	now := time.Date(2026, 12, 24, 9, 30, 0, 0, time.FixedZone("JST", 9*3600))
	p := &Publisher{
		Dir:   dir,
		Fetch: func() ([]store.PublicTool, error) { return tools, nil },
		Now:   func() time.Time { return now },
	}
	read := func() string {
		b, err := os.ReadFile(filepath.Join(dir, "status.json"))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}

	if changed, err := p.Publish(); err != nil || !changed {
		t.Fatal(changed, err)
	}
	want := `{"updated_at":"2026-12-24T09:30:00+09:00","tools":[{"name":"電動ドライバー","available":3,"total":5}]}`
	if read() != want {
		t.Fatalf("got %s", read())
	}

	now = now.Add(30 * time.Minute)
	if changed, err := p.Publish(); err != nil || changed || read() != want {
		t.Fatal("unchanged counts must not be rewritten", changed, err)
	}

	tools[0].Available = 2
	if changed, err := p.Publish(); err != nil || !changed || !strings.Contains(read(), `"updated_at":"2026-12-24T10:00:00+09:00"`) {
		t.Fatal(changed, err, read())
	}
}

func TestHandlerServesOnlyThePageAndTheStatus(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "status.json"), []byte(`{"tools":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "secret.db"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	h := Handler(dir)
	for _, c := range []struct {
		method, path string
		code         int
		contains     string
	}{
		{"GET", "/", http.StatusOK, "貸出可能な工具"},
		{"GET", "/status.json", http.StatusOK, `"tools"`},
		{"GET", "/secret.db", http.StatusNotFound, ""},
		{"POST", "/status.json", http.StatusMethodNotAllowed, ""},
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(c.method, c.path, nil))
		if rec.Code != c.code || !strings.Contains(rec.Body.String(), c.contains) {
			t.Errorf("%s %s = %d", c.method, c.path, rec.Code)
		}
	}
}
