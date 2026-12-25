package app_test

import (
	"strings"
	"testing"

	. "cctools/internal/app"
	"cctools/internal/store"
)

// The production list, taken from docs/工具リスト.pdf.
const centerTools, centerUnits = 155, 158

func toolsByName(t *testing.T, a *App) map[string]store.Tool {
	t.Helper()
	list, err := a.Tools()
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]store.Tool{}
	for _, tool := range list {
		out[tool.Name] = tool
	}
	return out
}

func TestTheCenterToolListIsImportedWithItsPictures(t *testing.T) {
	a := adminApp(t)
	SetAdminForTest(a, false) // the tool list does not ask for the password

	pending, err := a.CenterPending()
	if err != nil || pending != centerTools {
		t.Fatalf("pending = %d, %v", pending, err)
	}
	added, err := a.ImportCenter()
	if err != nil || added != centerTools {
		t.Fatalf("added = %d, %v", added, err)
	}

	tools := toolsByName(t, a)
	if len(tools) != centerTools {
		t.Fatalf("tools = %d", len(tools))
	}
	for name, tool := range tools {
		if tool.Location == "" || !tool.HasCode {
			t.Errorf("%s: location %q, has code %v", name, tool.Location, tool.HasCode)
		}
		switch tool.Details.Tag {
		case store.TagFree, store.TagLimited, store.TagNoLoan, store.TagAsk:
		default:
			t.Errorf("%s: class %q", name, tool.Details.Tag)
		}
	}
	items, err := a.Items()
	if err != nil || len(items) != centerUnits {
		t.Fatalf("units = %d, %v", len(items), err)
	}
	for _, it := range items {
		if it.Photo == "" {
			t.Errorf("%s has no picture", it.Name)
		}
	}

	// One of each kind of condition in the PDF.
	for name, want := range map[string]string{
		"ペンチ":           store.TagFree,    // 3 days for anyone
		"リベッター":         store.TagFree,    // after the safety course
		"ブロア":           store.TagLimited, // projects and thesis students only
		"ストレートエッジ ベベル型": store.TagLimited, // the text wins over the colour of the cell
		"卓上チップソーカッター":   store.TagNoLoan,
		"油圧手動排気管ベンダー":   store.TagAsk,
	} {
		tool, ok := tools[name]
		if !ok || tool.Details.Tag != want {
			t.Errorf("%s: registered %v, class %q, want %q", name, ok, tool.Details.Tag, want)
		}
	}
	if note := tools["リベッター"].Details.Note; !strings.Contains(note, "安全講習") {
		t.Errorf("note of a tool that needs the course: %q", note)
	}
	if got := tools["トルクレンチ"].Total; got != 4 {
		t.Errorf("torque wrenches = %d", got)
	}
	if _, ok := tools["かしめ工具"]; ok {
		t.Error("a struck out row was imported")
	}

	if pending, err = a.CenterPending(); err != nil || pending != 0 {
		t.Errorf("pending after import = %d, %v", pending, err)
	}
	if added, err = a.ImportCenter(); err != nil || added != 0 {
		t.Errorf("imported again: %d, %v", added, err)
	}
}

func TestImportingDoesNotReplaceAPictureAlreadyChosen(t *testing.T) {
	a := adminApp(t)
	_, mine := redPNG(t)
	codes, err := a.AddTool("ペンチ", 1, mine)
	if err != nil {
		t.Fatal(err)
	}
	before := PhotoURLForTest(a, codes[0])
	bare, err := a.AddTool("ニッパー", 1, "")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := a.ImportCenter(); err != nil {
		t.Fatal(err)
	}
	if after := PhotoURLForTest(a, codes[0]); after != before {
		t.Errorf("the chosen picture changed: %s -> %s", before, after)
	}
	if PhotoURLForTest(a, bare[0]) == "" {
		t.Error("a tool without a picture got none")
	}
}
