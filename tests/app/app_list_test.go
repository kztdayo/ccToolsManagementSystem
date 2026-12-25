package app_test

import (
	"testing"

	. "cctools/internal/app"
)

// These are refused before a file is asked for.
func TestTheToolListIsNotSavedWithoutGoodReason(t *testing.T) {
	a := adminApp(t)
	_, url := redPNG(t)
	code := must(t)(a.AddTool("ペンチ", 1, ""))[0]
	codeless := must(t)(a.AddCodelessTool("ビット一式", 1, url))[0]

	for what, c := range map[string]struct {
		codes   []string
		percent int
		want    string
	}{
		"too small": {[]string{code}, 70, "大きさは80%から200%の間にしてください"},
		"too large": {[]string{code}, 250, "大きさは80%から200%の間にしてください"},
		"nothing":   {nil, 100, "印刷する工具を選んでください"},
		"no code":   {[]string{codeless}, 100, "ラベルを作れない工具です: " + codeless},
	} {
		path, err := a.SaveLabelList(c.codes, c.percent)
		if path != "" || err == nil || err.Error() != c.want {
			t.Errorf("%s: %q %v", what, path, err)
		}
	}
}

// The pages for the printer follow the same rules as the saved ones.
func TestTheSelectedToolsCanBePrinted(t *testing.T) {
	a := adminApp(t)
	_, url := redPNG(t)
	code := must(t)(a.AddTool("ペンチ", 1, ""))[0]
	codeless := must(t)(a.AddCodelessTool("ビット一式", 1, url))[0]
	SetAdminForTest(a, false) // the tool list is open without the second password

	for what, print := range map[string]func([]string) ([]string, error){
		"stickers": a.LabelPages,
		"list":     func(c []string) ([]string, error) { return a.LabelListPages(c, 100) },
	} {
		if pages, err := print([]string{code}); err != nil || len(pages) != 1 {
			t.Errorf("%s: %d pages, %v", what, len(pages), err)
		}
		if _, err := print([]string{codeless}); err == nil || err.Error() != "ラベルを作れない工具です: "+codeless {
			t.Errorf("%s, no code: %v", what, err)
		}
		if _, err := print(nil); err == nil || err.Error() != "印刷する工具を選んでください" {
			t.Errorf("%s, nothing: %v", what, err)
		}
	}
	if _, err := a.LabelListPages([]string{code}, 70); err == nil {
		t.Error("too small a size accepted")
	}
}
