package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// A picture chosen for a tool is also kept in center_photos of the source, under
// the next number, so that it is built into the program from the next build on.
// A PC that only has the program has no such folder.

// sourcePhotos is center_photos of the source the program was built from, or ""
// where there is none.
func sourcePhotos() string {
	_, file, _, ok := runtime.Caller(0)
	dir := filepath.Join(filepath.Dir(file), "center_photos")
	if !ok || !filepath.IsAbs(dir) {
		return ""
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return ""
	}
	return dir
}

// sourcePhoto is where a picture of the list is in the source folder, if it is there.
func (a *App) sourcePhoto(name string) (string, bool) {
	if a.photoSource == "" || name != filepath.Base(name) || filepath.Ext(name) != ".jpg" {
		return "", false
	}
	path := filepath.Join(a.photoSource, name)
	_, err := os.Stat(path)
	return path, err == nil
}

// listPicture reports whether name is a picture of the list: built in, or so far
// only in the source.
func (a *App) listPicture(name string) bool {
	_, inSource := a.sourcePhoto(name)
	return inSource || builtIn(name)
}

// savePictured is saveList after a picture was chosen for a tool: the picture is
// kept in the source too, and the list names it. picture is a PNG, or nil when
// none was chosen. Call it with mu held.
func (a *App) savePictured(tool string, picture []byte) error {
	if picture == nil || a.photoSource == "" {
		return a.saveList()
	}
	name, kept := a.keepPhoto(picture)
	var named map[string]string
	if kept == nil {
		named = map[string]string{tool: name}
	}
	if err := a.saveNamed(named); err != nil {
		return err
	}
	if kept != nil {
		return fmt.Errorf("写真は設定しましたが、center_photos に保存できませんでした: %w", kept)
	}
	return nil
}

// keepPhoto writes a PNG into the source folder as the next numbered JPEG, the
// form of the built-in pictures, and returns its name.
func (a *App) keepPhoto(picture []byte) (string, error) {
	highest, err := a.highestPhoto()
	if err != nil {
		return "", err
	}
	img, err := png.Decode(bytes.NewReader(picture))
	if err != nil {
		return "", err
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: 85}); err != nil {
		return "", err
	}
	name := fmt.Sprintf("%03d.jpg", highest+1)
	path := filepath.Join(a.photoSource, name)
	// In one step, so that a build never takes in half a picture.
	if err := os.WriteFile(path+".tmp", out.Bytes(), 0o644); err != nil {
		return "", err
	}
	return name, os.Rename(path+".tmp", path)
}

// removeUnused takes out of the source the pictures that the list named before
// and no longer does, because the tool was deleted or given another one. The
// pictures of the built-in list stay.
func (a *App) removeUnused(before []centerTool) error {
	after, err := a.toolList()
	if err != nil {
		return err
	}
	var builtInList []centerTool
	if err := json.Unmarshal(centerJSON, &builtInList); err != nil {
		return err
	}
	used := map[string]bool{}
	for _, t := range append(after, builtInList...) {
		used[t.Photo] = true
	}
	for _, t := range before {
		if path, ok := a.sourcePhoto(t.Photo); ok && !used[t.Photo] {
			if err := os.Remove(path); err != nil {
				return err
			}
		}
	}
	return nil
}

// highestPhoto is the highest number any picture has had: in the source folder,
// built in, or named by the list although the file is gone.
func (a *App) highestPhoto() (int, error) {
	inSource, err := os.ReadDir(a.photoSource)
	if err != nil {
		return 0, err
	}
	built, err := centerPhotos.ReadDir("center_photos")
	if err != nil {
		return 0, err
	}
	list, err := a.toolList()
	if err != nil {
		return 0, err
	}
	var names []string
	for _, e := range append(inSource, built...) {
		names = append(names, e.Name())
	}
	for _, t := range list {
		names = append(names, t.Photo)
	}
	highest := 0
	for _, name := range names {
		if digits, ok := strings.CutSuffix(name, ".jpg"); ok {
			if n, err := strconv.Atoi(digits); err == nil {
				highest = max(highest, n)
			}
		}
	}
	return highest, nil
}
