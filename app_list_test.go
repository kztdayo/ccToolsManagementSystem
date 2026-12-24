package main

import "testing"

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
