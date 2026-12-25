package photo_test

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	. "cctools/internal/photo"
)

const c1, c2 = "2000000100012", "2000000100029"

func picture(t *testing.T, c color.Color) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 3))
	for x := range 4 {
		for y := range 3 {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func dataURL(mime string, data []byte) string {
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data)
}

// file returns what is stored for a code, or nil.
func file(t *testing.T, f Folder, code string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(string(f), code+".png"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return data
}

func give(t *testing.T, f Folder, chosen []byte, added, existing []string) {
	t.Helper()
	if err := f.Give(chosen, added, existing); err != nil {
		t.Fatal(err)
	}
}

func TestDecodeAcceptsOnlyPNG(t *testing.T) {
	red := picture(t, color.RGBA{255, 0, 0, 255})
	got, err := Decode(dataURL("image/png", red))
	if err != nil || !bytes.Equal(got, red) {
		t.Fatalf("png: %v", err)
	}
	var j bytes.Buffer
	if err := jpeg.Encode(&j, image.NewRGBA(image.Rect(0, 0, 2, 2)), nil); err != nil {
		t.Fatal(err)
	}
	for name, in := range map[string]string{
		"empty":      "",
		"jpeg":       dataURL("image/jpeg", j.Bytes()),
		"not a png":  dataURL("image/png", []byte("hello")),
		"not base64": "data:image/png;base64,@@@",
		"too large":  dataURL("image/png", append(bytes.Clone(red), make([]byte, 2<<20)...)),
	} {
		if _, err := Decode(in); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestAChosenPictureIsSavedUnderEveryCode(t *testing.T) {
	f := Folder(filepath.Join(t.TempDir(), "photos")) // not created yet
	red := picture(t, color.RGBA{255, 0, 0, 255})
	give(t, f, red, []string{c1, c2}, nil)
	for _, code := range []string{c1, c2} {
		if !bytes.Equal(file(t, f, code), red) {
			t.Errorf("%s.png is missing or wrong", code)
		}
	}
}

func TestNewUnitsGetACopyOfTheToolsPicture(t *testing.T) {
	const c3 = "2000000100036"
	f := Folder(t.TempDir())
	red := picture(t, color.RGBA{255, 0, 0, 255})
	give(t, f, nil, []string{c1}, nil) // no picture anywhere: nothing to do
	if file(t, f, c1) != nil {
		t.Error("a file appeared from nowhere")
	}
	give(t, f, red, []string{c2}, nil)
	give(t, f, nil, []string{c3}, []string{c1, c2})
	if !bytes.Equal(file(t, f, c3), red) {
		t.Error("not copied to the new unit")
	}
	if file(t, f, c1) != nil {
		t.Error("an old unit was changed without a new picture")
	}
}

func TestANewPictureReplacesTheToolsPictures(t *testing.T) {
	f := Folder(t.TempDir())
	red, blue := picture(t, color.RGBA{255, 0, 0, 255}), picture(t, color.RGBA{0, 0, 255, 255})
	give(t, f, red, []string{c1}, nil)
	give(t, f, blue, []string{c2}, []string{c1})
	if !bytes.Equal(file(t, f, c1), blue) || !bytes.Equal(file(t, f, c2), blue) {
		t.Error("not replaced")
	}
}

func TestOnlyToolCodesBecomeFileNames(t *testing.T) {
	dir := t.TempDir()
	f := Folder(filepath.Join(dir, "photos"))
	red := picture(t, color.RGBA{255, 0, 0, 255})
	for _, code := range []string{"../escaped", "", "4901234567894"} {
		if err := f.Give(red, []string{code}, nil); err == nil {
			t.Errorf("%q accepted", code)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "escaped.png")); !os.IsNotExist(err) {
		t.Error("written outside the folder")
	}
}

func TestURLFollowsTheFile(t *testing.T) {
	f := Folder(t.TempDir())
	if u := f.URL(c1); u != "" {
		t.Errorf("no file: %q", u)
	}
	give(t, f, picture(t, color.RGBA{255, 0, 0, 255}), []string{c1}, nil)
	first := f.URL(c1)
	if !strings.HasPrefix(first, "/photos/"+c1+".png?v=") {
		t.Fatalf("url: %q", first)
	}
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(filepath.Join(string(f), c1+".png"), later, later); err != nil {
		t.Fatal(err)
	}
	if f.URL(c1) == first {
		t.Error("a replaced picture keeps its old address")
	}
}

func TestMiddlewareServesOnlyPictures(t *testing.T) {
	dir := t.TempDir()
	f := Folder(filepath.Join(dir, "photos"))
	red := picture(t, color.RGBA{255, 0, 0, 255})
	give(t, f, red, []string{c1}, nil)
	if err := os.WriteFile(filepath.Join(dir, "secret.png"), red, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(string(f), "notes.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("next")) })
	get := func(folder Folder, method, target string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		folder.Middleware(next).ServeHTTP(w, httptest.NewRequest(method, target, nil))
		return w
	}

	w := get(f, "GET", "/photos/"+c1+".png?v=1")
	if w.Code != 200 || w.Header().Get("Content-Type") != "image/png" || !bytes.Equal(w.Body.Bytes(), red) {
		t.Errorf("picture: %d %s", w.Code, w.Header().Get("Content-Type"))
	}
	for _, target := range []string{
		"/photos/" + c2 + ".png", "/photos/notes.txt", "/photos/..%2fsecret.png", "/photos/",
	} {
		if w := get(f, "GET", target); w.Code != 404 {
			t.Errorf("%s: %d %s", target, w.Code, w.Body)
		}
	}
	if w := get(f, "POST", "/photos/"+c1+".png"); w.Code != 405 {
		t.Errorf("POST: %d", w.Code)
	}
	if w := get(f, "GET", "/index.html"); w.Body.String() != "next" {
		t.Errorf("other paths: %s", w.Body)
	}
	if w := get("", "GET", "/photos/"+c1+".png"); w.Code != 404 {
		t.Errorf("no folder: %d", w.Code)
	}
}

func TestCopyToKeepsABackupUpToDate(t *testing.T) {
	dir := t.TempDir()
	f := Folder(filepath.Join(dir, "photos"))
	copied := Folder(filepath.Join(dir, "backup", "photos"))
	copyNow := func() {
		t.Helper()
		if err := f.CopyTo(string(copied)); err != nil {
			t.Fatal(err)
		}
	}
	copyNow() // there is no picture folder yet: nothing to do

	red, blue := picture(t, color.RGBA{255, 0, 0, 255}), picture(t, color.RGBA{0, 0, 255, 255})
	give(t, f, red, []string{c1, c2}, nil)
	for _, name := range []string{"notes.txt", c1 + ".png.tmp", "holiday.png"} {
		if err := os.WriteFile(filepath.Join(string(f), name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	copyNow()
	if !bytes.Equal(file(t, copied, c1), red) || !bytes.Equal(file(t, copied, c2), red) {
		t.Fatal("pictures were not copied")
	}
	if entries, err := os.ReadDir(string(copied)); err != nil || len(entries) != 2 {
		t.Errorf("other files were copied: %v %v", entries, err)
	}

	// An unchanged picture is left alone. Spoiling the copy while keeping its
	// size and date shows whether it was written again.
	path := filepath.Join(string(copied), c2+".png")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	spoiled := bytes.Repeat([]byte("x"), len(red))
	if err := os.WriteFile(path, spoiled, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	copyNow()
	if !bytes.Equal(file(t, copied, c2), spoiled) {
		t.Error("an unchanged picture was copied again")
	}

	// A replaced picture is copied even if its date is older than the copy, and
	// a picture gone from the folder stays in the backup.
	give(t, f, blue, []string{c1}, nil)
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(filepath.Join(string(f), c1+".png"), old, old); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(string(f), c2+".png")); err != nil {
		t.Fatal(err)
	}
	copyNow()
	if !bytes.Equal(file(t, copied, c1), blue) {
		t.Error("the replaced picture was not copied")
	}
	if file(t, copied, c2) == nil {
		t.Error("a picture was removed from the backup")
	}
}
