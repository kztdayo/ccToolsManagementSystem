package app_test

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	. "cctools/internal/app"
	"cctools/internal/store"
)

// adminApp is an app with the admin screen open, on an empty database.
func adminApp(t *testing.T) *App {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "cctools.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return NewForTest(dir, st)
}

func redPNG(t *testing.T) ([]byte, string) {
	t.Helper()
	return colourPNG(t, color.RGBA{255, 0, 0, 255})
}

// colourPNG is a small picture, as a file and as the screen would send it.
func colourPNG(t *testing.T, c color.Color) ([]byte, string) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, c)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes(), "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}

func hasPicture(a *App, code string, want []byte) bool {
	got, err := os.ReadFile(filepath.Join(DataDirForTest(a), "photos", code+".png"))
	return err == nil && bytes.Equal(got, want)
}

func must(t *testing.T) func([]string, error) []string {
	t.Helper()
	return func(codes []string, err error) []string {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return codes
	}
}

func TestAddingALabelledToolSavesAPictureForEachCode(t *testing.T) {
	a := adminApp(t)
	data, url := redPNG(t)

	first := must(t)(a.AddTool("ペンチ", 2, "")) // the picture is optional
	if hasPicture(a, first[0], data) {
		t.Fatal("a picture without one being chosen")
	}
	second := must(t)(a.AddTool("ペンチ", 1, url))
	third := must(t)(a.AddTool("ペンチ", 1, ""))
	for _, code := range append(append(first, second...), third...) {
		if !hasPicture(a, code, data) {
			t.Errorf("%s.png is missing", code)
		}
	}
}

func TestANewToolWithoutACodeNeedsAPicture(t *testing.T) {
	a := adminApp(t)
	data, url := redPNG(t)

	if _, err := a.AddCodelessTool("ビット一式", 1, ""); err == nil {
		t.Fatal("accepted without a picture")
	}
	first := must(t)(a.AddCodelessTool("ビット一式", 2, url))
	more := must(t)(a.AddCodelessTool("ビット一式", 1, ""))
	for _, code := range append(first, more...) {
		if !hasPicture(a, code, data) {
			t.Errorf("%s.png is missing", code)
		}
	}
}

func TestAPictureThatCannotBeReadRegistersNothing(t *testing.T) {
	a := adminApp(t)
	if _, err := a.AddTool("きり", 1, "data:image/png;base64,AAAA"); err == nil {
		t.Fatal("accepted")
	}
	tools, err := a.Tools()
	if err != nil || len(tools) != 0 {
		t.Fatalf("tools = %+v %v", tools, err)
	}
}

func TestScreensGetThePictures(t *testing.T) {
	a := adminApp(t)
	_, url := redPNG(t)
	with := must(t)(a.AddTool("ペンチ", 1, url))[0]
	without := must(t)(a.AddTool("きり", 1, ""))[0]
	codeless := must(t)(a.AddCodelessTool("ビット一式", 2, url))

	items, err := a.Items()
	if err != nil {
		t.Fatal(err)
	}
	byCode := map[string]string{}
	for _, it := range items {
		byCode[it.JAN] = it.Photo
	}
	if byCode[with] == "" || byCode[with] != PhotoURLForTest(a, with) || byCode[without] != "" {
		t.Errorf("list: with=%q without=%q", byCode[with], byCode[without])
	}

	// The tile of a tool shows a unit that has a picture.
	if err := os.Remove(filepath.Join(DataDirForTest(a), "photos", codeless[0]+".png")); err != nil {
		t.Fatal(err)
	}
	list, err := a.CodelessTools()
	if err != nil || len(list) != 1 || list[0].Tool.Photo != PhotoURLForTest(a, codeless[1]) {
		t.Fatalf("tiles: %+v %v", list, err)
	}
}

func toolID(t *testing.T, a *App, name string) int64 {
	t.Helper()
	tools, err := a.Tools()
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range tools {
		if tool.Name == name {
			return tool.ID
		}
	}
	t.Fatalf("no tool %q", name)
	return 0
}

func TestARegisteredToolCanBeGivenAPicture(t *testing.T) {
	a := adminApp(t)
	red, redURL := redPNG(t)
	codes := must(t)(a.AddTool("ペンチ", 2, ""))
	other := must(t)(a.AddTool("きり", 1, ""))[0]
	id := toolID(t, a, "ペンチ")

	if err := a.SetToolPhoto(id, redURL); err != nil {
		t.Fatal(err)
	}
	for _, code := range codes {
		if !hasPicture(a, code, red) {
			t.Errorf("%s.png is missing", code)
		}
	}
	if PhotoURLForTest(a, other) != "" {
		t.Error("another tool got the picture")
	}

	blue, blueURL := colourPNG(t, color.RGBA{0, 0, 255, 255})
	if err := a.SetToolPhoto(id, blueURL); err != nil {
		t.Fatal(err)
	}
	for _, code := range codes {
		if !hasPicture(a, code, blue) {
			t.Errorf("%s.png was not replaced", code)
		}
	}
}

func TestAPictureIsNotSetWithoutGoodReason(t *testing.T) {
	a := adminApp(t)
	_, url := redPNG(t)
	code := must(t)(a.AddTool("一覧にないペンチ", 1, ""))[0]
	id := toolID(t, a, "一覧にないペンチ")

	refused := func(what string, err error, want string) {
		t.Helper()
		if err == nil || err.Error() != want {
			t.Errorf("%s: %v, want %q", what, err, want)
		}
	}
	refused("no picture", a.SetToolPhoto(id, ""), "写真を選んでください")
	refused("unreadable", a.SetToolPhoto(id, "data:image/png;base64,AAAA"), "写真を読み込めません")
	refused("unknown tool", a.SetToolPhoto(id+100, url), "登録されていない工具です")

	SetUnlockedForTest(a, false)
	_, locked := a.Items()
	if locked == nil {
		t.Fatal("the screen is not locked")
	}
	refused("locked screen", a.SetToolPhoto(id, url), locked.Error())

	if PhotoURLForTest(a, code) != "" {
		t.Error("a picture was saved")
	}
}
