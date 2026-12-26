package app_test

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	. "cctools/internal/app"
)

// redPhoto is a picture as the screen sends it, red all over.
func redPhoto(t *testing.T) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{255, 0, 0, 255}), image.Point{}, draw.Src)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}

// nextPhoto is the name the k-th picture added gets. The count goes on from the
// highest number built in, which grows as pictures are added to the source.
func nextPhoto(t *testing.T, k int) string {
	t.Helper()
	highest := 0
	for _, name := range sourceFiles(t, "../../internal/app/center_photos") {
		if n, err := strconv.Atoi(strings.TrimSuffix(name, ".jpg")); err == nil {
			highest = max(highest, n)
		}
	}
	return fmt.Sprintf("%03d.jpg", highest+k)
}

// sourced is an app whose pictures are also kept in the folder it returns.
func sourced(t *testing.T) (*App, string) {
	t.Helper()
	a := adminApp(t)
	dir := t.TempDir()
	SetPhotoSourceForTest(a, dir)
	return a, dir
}

func sourceFiles(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func TestAChosenPictureIsKeptInTheSourceUnderTheNextNumber(t *testing.T) {
	a, dir := sourced(t)

	must(t)(a.AddTool("確認用レンチ", 1, redPhoto(t)))
	// The count goes on from the highest number built in.
	file, err := os.Open(filepath.Join(dir, nextPhoto(t, 1)))
	if err != nil {
		t.Fatal(err)
	}
	picture, err := jpeg.Decode(file)
	file.Close() // an open file cannot be removed on Windows
	if err != nil {
		t.Fatal(err)
	}
	if r, g, b, _ := picture.At(8, 8).RGBA(); r>>8 < 200 || g>>8 > 60 || b>>8 > 60 {
		t.Errorf("colour = %d %d %d", r>>8, g>>8, b>>8)
	}
	if got := listed(t, a)["確認用レンチ"].Photo; got != nextPhoto(t, 1) {
		t.Errorf("listed photo = %q", got)
	}

	id := toolsByName(t, a)["確認用レンチ"].ID
	if err := a.SetToolPhoto(id, redPhoto(t)); err != nil {
		t.Fatal(err)
	}
	// The picture before is used by no tool any more, so it goes.
	if got := sourceFiles(t, dir); !slices.Equal(got, []string{nextPhoto(t, 2)}) {
		t.Errorf("source = %v", got)
	}
	// A later change keeps the name.
	if err := a.SetToolLocation(id, "棚A"); err != nil {
		t.Fatal(err)
	}
	if got := listed(t, a)["確認用レンチ"].Photo; got != nextPhoto(t, 2) {
		t.Errorf("listed photo = %q", got)
	}
}

func TestANewPictureTakesTheFormerOnesPlaceInTheList(t *testing.T) {
	a, _ := sourced(t)
	must(t)(a.AddTool("ブロア", 1, "")) // a listed tool, with picture 001.jpg
	if got := listed(t, a)["ブロア"].Photo; got != "001.jpg" {
		t.Fatalf("listed photo = %q", got)
	}
	if err := a.SetToolPhoto(toolsByName(t, a)["ブロア"].ID, redPhoto(t)); err != nil {
		t.Fatal(err)
	}
	if got := listed(t, a)["ブロア"].Photo; got != nextPhoto(t, 1) {
		t.Errorf("listed photo = %q", got)
	}
}

func TestTheNumberFollowsTheHighestOne(t *testing.T) {
	a, dir := sourced(t)
	if err := os.WriteFile(filepath.Join(dir, nextPhoto(t, 100)), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	must(t)(a.AddTool("確認用レンチ", 1, redPhoto(t)))
	if got := sourceFiles(t, dir); !slices.Equal(got, []string{nextPhoto(t, 100), nextPhoto(t, 101)}) {
		t.Fatalf("source = %v", got)
	}
	// A number the list still names is not used again.
	if err := os.Remove(filepath.Join(dir, nextPhoto(t, 101))); err != nil {
		t.Fatal(err)
	}
	must(t)(a.AddTool("確認用スパナ", 1, redPhoto(t)))
	if got := sourceFiles(t, dir); !slices.Equal(got, []string{nextPhoto(t, 100), nextPhoto(t, 102)}) {
		t.Errorf("source = %v", got)
	}
}

func TestOnlyAChosenPictureIsKept(t *testing.T) {
	a, dir := sourced(t)
	must(t)(a.AddTool("確認用レンチ", 1, redPhoto(t)))
	must(t)(a.AddTool("確認用レンチ", 1, "")) // the new unit gets a copy
	must(t)(a.AddTool("確認用スパナ", 1, ""))
	if got := sourceFiles(t, dir); !slices.Equal(got, []string{nextPhoto(t, 1)}) {
		t.Errorf("source = %v", got)
	}
}

// Before the program is built again, the picture is taken from the source.
func TestAKeptPictureIsUsedBeforeTheNextBuild(t *testing.T) {
	a, dir := sourced(t)
	code := must(t)(a.AddTool("確認用レンチ", 1, redPhoto(t)))[0]

	b := adminApp(t)
	SetPhotoSourceForTest(b, dir)
	data, err := os.ReadFile(listFile(a))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(listFile(b), data, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := b.ImportCenter(); err != nil {
		t.Fatal(err)
	}
	if PhotoURLForTest(b, code) == "" {
		t.Error("the picture was not given back")
	}
}

func TestAFailureToKeepAPictureIsReported(t *testing.T) {
	a := adminApp(t)
	notFolder := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(notFolder, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	SetPhotoSourceForTest(a, notFolder)

	_, err := a.AddTool("確認用レンチ", 1, redPhoto(t))
	if err == nil || !strings.Contains(err.Error(), "center_photos") {
		t.Errorf("error = %v", err)
	}
	// The tool is registered and listed all the same.
	if listed(t, a)["確認用レンチ"].Codes == nil {
		t.Error("the tool is not listed")
	}
}

func TestTheSourceFolderOfThePicturesIsFound(t *testing.T) {
	want, err := os.Stat("../../internal/app/center_photos")
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.Stat(SourcePhotosForTest())
	if err != nil || !os.SameFile(want, got) {
		t.Errorf("found %q", SourcePhotosForTest())
	}
}

// deleter is a sourced app whose password for deleting is 4821.
func deleter(t *testing.T) (*App, string) {
	t.Helper()
	a, dir := sourced(t)
	if err := SavePINForTest(a, "4821"); err != nil {
		t.Fatal(err)
	}
	return a, dir
}

func TestAPictureInTheSourceGoesWithTheLastUnitOfItsTool(t *testing.T) {
	a, dir := deleter(t)
	codes := must(t)(a.AddTool("確認用レンチ", 2, redPhoto(t)))

	if err := a.DeleteUnits(codes[:1], "4821"); err != nil {
		t.Fatal(err)
	}
	if got := sourceFiles(t, dir); !slices.Equal(got, []string{nextPhoto(t, 1)}) {
		t.Errorf("with a unit left: %v", got)
	}
	if err := a.DeleteUnits(codes[1:], "4821"); err != nil {
		t.Fatal(err)
	}
	if got := sourceFiles(t, dir); len(got) != 0 {
		t.Errorf("with the tool gone: %v", got)
	}
}

func TestThePicturesOfTheBuiltInListStayInTheSource(t *testing.T) {
	a, dir := deleter(t)
	// The picture of ブロア in the built-in list.
	if err := os.WriteFile(filepath.Join(dir, "001.jpg"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	codes := must(t)(a.AddTool("ブロア", 1, ""))
	if err := a.SetToolPhoto(toolsByName(t, a)["ブロア"].ID, redPhoto(t)); err != nil {
		t.Fatal(err)
	}
	if got := sourceFiles(t, dir); !slices.Equal(got, []string{"001.jpg", nextPhoto(t, 1)}) {
		t.Fatalf("after replacing: %v", got)
	}
	if err := a.DeleteUnits(codes, "4821"); err != nil {
		t.Fatal(err)
	}
	if got := sourceFiles(t, dir); !slices.Equal(got, []string{"001.jpg"}) {
		t.Errorf("after deleting: %v", got)
	}
}

func TestAPictureAnotherToolStillNamesStays(t *testing.T) {
	a, dir := deleter(t)
	codes := must(t)(a.AddTool("確認用レンチ", 1, redPhoto(t)))
	// Another tool of the list, not registered yet, names the same picture.
	data, err := os.ReadFile(listFile(a))
	if err != nil {
		t.Fatal(err)
	}
	data = bytes.Replace(data, []byte("["), []byte(`[{"name": "確認用スパナ", "photo": "`+nextPhoto(t, 1)+`", "details": {}},`), 1)
	if err := os.WriteFile(listFile(a), data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := a.DeleteUnits(codes, "4821"); err != nil {
		t.Fatal(err)
	}
	if got := sourceFiles(t, dir); !slices.Equal(got, []string{nextPhoto(t, 1)}) {
		t.Errorf("source = %v", got)
	}
}
