// Package photo keeps the picture of each tool unit as <code>.png in one folder.
// The files are the record: a picture put there by hand is shown too.
package photo

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"cctools/internal/jan"
)

// Folder holds the pictures.
type Folder string

const (
	prefix   = "/photos/"
	ext      = ".png"
	maxBytes = 2 << 20
)

var errPicture = errors.New("写真を読み込めません")

// Decode reads the PNG data URL made by the screen.
func Decode(dataURL string) ([]byte, error) {
	body, ok := strings.CutPrefix(dataURL, "data:image/png;base64,")
	if !ok {
		return nil, errPicture
	}
	data, err := base64.StdEncoding.DecodeString(body)
	if err != nil || len(data) > maxBytes {
		return nil, errPicture
	}
	if _, err := png.DecodeConfig(bytes.NewReader(data)); err != nil {
		return nil, errPicture
	}
	return data, nil
}

// path is where the picture of a unit is. Only tool codes become file names.
func (f Folder) path(code string) (string, bool) {
	if f == "" || !jan.IsToolCode(code) {
		return "", false
	}
	return filepath.Join(string(f), code+ext), true
}

// Give puts pictures on newly registered units of one tool. A chosen picture
// becomes the picture of all its units; without one the new units get a copy of
// the picture the tool already has.
func (f Folder) Give(chosen []byte, added, existing []string) error {
	targets := added
	if chosen != nil {
		targets = append(append([]string{}, existing...), added...)
	} else {
		for _, code := range existing {
			path, ok := f.path(code)
			if !ok {
				continue
			}
			data, err := os.ReadFile(path)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return err
			}
			chosen = data
			break
		}
	}
	if chosen == nil {
		return nil
	}
	for _, code := range targets {
		if err := f.write(code, chosen); err != nil {
			return err
		}
	}
	return nil
}

// Remove takes away the pictures of the units that have one.
func (f Folder) Remove(codes []string) error {
	var failed []error
	for _, code := range codes {
		if path, ok := f.path(code); ok {
			if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
				failed = append(failed, err)
			}
		}
	}
	return errors.Join(failed...)
}

// write replaces a picture in one step, so that no half file is ever shown.
func (f Folder) write(code string, data []byte) error {
	path, ok := f.path(code)
	if !ok {
		return errors.New("写真を保存できない工具コードです: " + code)
	}
	if err := f.Make(); err != nil {
		return err
	}
	if err := os.WriteFile(path+".tmp", data, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

// Make creates the folder.
func (f Folder) Make() error { return os.MkdirAll(string(f), 0o700) }

// URL is the address of a unit's picture for the screens, or "" without one. It
// changes when the file does, so that a replaced picture is loaded again.
func (f Folder) URL(code string) string {
	path, ok := f.path(code)
	if !ok {
		return ""
	}
	info, err := os.Stat(path)
	if err != nil {
		return ""
	}
	return prefix + code + ext + "?v=" + strconv.FormatInt(info.ModTime().UnixNano(), 10)
}

// Middleware answers requests for pictures and passes all others on.
func (f Folder) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name, ok := strings.CutPrefix(r.URL.Path, prefix)
		if !ok {
			next.ServeHTTP(w, r)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		code, isPNG := strings.CutSuffix(name, ext)
		path, valid := f.path(code)
		if !isPNG || !valid {
			http.NotFound(w, r)
			return
		}
		file, err := os.Open(path)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer file.Close()
		info, err := file.Stat()
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeContent(w, r, name, info.ModTime(), file)
	})
}

// CopyTo brings a backup of the pictures in dir up to date. New and changed
// pictures are copied; ones that are gone from the folder stay in the backup.
func (f Folder) CopyTo(dir string) error {
	entries, err := os.ReadDir(string(f))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	backup := Folder(dir)
	for _, e := range entries {
		name := e.Name()
		code := strings.TrimSuffix(name, filepath.Ext(name))
		path, ok := f.path(code)
		if !ok || !strings.EqualFold(filepath.Ext(name), ext) {
			continue
		}
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		to, _ := backup.path(code)
		// Drives formatted as FAT keep times to two seconds only.
		old, err := os.Stat(to)
		if err == nil && old.Size() == info.Size() && old.ModTime().Sub(info.ModTime()).Abs() <= 2*time.Second {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := backup.write(code, data); err != nil {
			return err
		}
		if err := os.Chtimes(to, info.ModTime(), info.ModTime()); err != nil {
			return err
		}
	}
	return nil
}
