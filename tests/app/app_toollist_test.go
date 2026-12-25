package app_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	. "cctools/internal/app"
	"cctools/internal/store"
)

// entry is one tool as center_tools.json records it.
type entry struct {
	Name     string        `json:"name"`
	Location string        `json:"location"`
	Count    int           `json:"count"`
	Codeless bool          `json:"codeless"`
	Codes    []string      `json:"codes"`
	Photo    string        `json:"photo"`
	Details  store.Details `json:"details"`
}

func listFile(a *App) string { return filepath.Join(DataDirForTest(a), "center_tools.json") }

// listed reads the list of the data folder, by name.
func listed(t *testing.T, a *App) map[string]entry {
	t.Helper()
	data, err := os.ReadFile(listFile(a))
	if err != nil {
		t.Fatal(err)
	}
	var list []entry
	if err := json.Unmarshal(data, &list); err != nil {
		t.Fatal(err)
	}
	out := map[string]entry{}
	for _, e := range list {
		if _, twice := out[e.Name]; twice {
			t.Fatalf("%s is listed twice", e.Name)
		}
		out[e.Name] = e
	}
	return out
}

// codesByName is the codes of the units on the tool list.
func codesByName(t *testing.T, a *App) map[string][]string {
	t.Helper()
	items, err := a.Items()
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]string{}
	for _, it := range items {
		out[it.Name] = append(out[it.Name], it.JAN)
	}
	return out
}

// mirrored fails unless every registered tool is in the list with its codes.
func mirrored(t *testing.T, a *App) {
	t.Helper()
	list := listed(t, a)
	for name, codes := range codesByName(t, a) {
		if !slices.Equal(list[name].Codes, codes) {
			t.Errorf("%s: listed %v, registered %v", name, list[name].Codes, codes)
		}
	}
}

func TestEveryChangeToAToolIsWrittenToTheListFile(t *testing.T) {
	a := adminApp(t)
	if err := SavePINForTest(a, "4821"); err != nil {
		t.Fatal(err)
	}
	codes := must(t)(a.AddTool("新しい工具", 2, ""))
	list := listed(t, a)
	got := list["新しい工具"]
	if len(list) != centerTools+1 || !slices.Equal(got.Codes, codes) || got.Count != 2 || got.Codeless || got.Photo != "" {
		t.Fatalf("after adding: %d entries, %+v", len(list), got)
	}

	id := toolsByName(t, a)["新しい工具"].ID
	if err := a.SetToolLocation(id, "棚A"); err != nil {
		t.Fatal(err)
	}
	details := store.Details{Description: "試し切りに使う <b>&</b>", Category: "切削"}
	if err := a.SetToolDetails(id, details); err != nil {
		t.Fatal(err)
	}
	_, picture := redPNG(t)
	if err := a.SetToolPhoto(id, picture); err != nil {
		t.Fatal(err)
	}
	got = listed(t, a)["新しい工具"]
	if got.Location != "棚A" || got.Details != details || got.Photo != codes[0]+".png" {
		t.Errorf("after editing: %+v", got)
	}

	if err := a.DeleteUnits(codes[:1], "4821"); err != nil {
		t.Fatal(err)
	}
	got = listed(t, a)["新しい工具"]
	if !slices.Equal(got.Codes, codes[1:]) || got.Count != 1 || got.Photo != codes[1]+".png" {
		t.Errorf("after deleting one unit: %+v", got)
	}
	if err := a.DeleteUnits(codes[1:], "4821"); err != nil {
		t.Fatal(err)
	}
	if list = listed(t, a); len(list) != centerTools {
		t.Errorf("after deleting the tool: %d entries, %+v", len(list), list["新しい工具"])
	}

	if _, err := a.ImportFloor1(); err != nil {
		t.Fatal(err)
	}
	mirrored(t, a)
	if _, err := a.ImportCenter(); err != nil {
		t.Fatal(err)
	}
	mirrored(t, a)
}

func TestAToolAddedByHandTakesWhatTheListSaysAboutIt(t *testing.T) {
	a := adminApp(t)
	codes := must(t)(a.AddTool("ブロア", 1, ""))
	tool := toolsByName(t, a)["ブロア"]
	// It is for projects only; adding it by hand must not lose that.
	if tool.Details.Tag != store.TagLimited || tool.Details.Description == "" || tool.Location != "保管庫・引き違いD" {
		t.Errorf("registered as %+v at %q", tool.Details, tool.Location)
	}
	if PhotoURLForTest(a, codes[0]) == "" {
		t.Error("the picture of the list was not given")
	}
	got := listed(t, a)["ブロア"]
	if !slices.Equal(got.Codes, codes) || got.Details != tool.Details || got.Photo != "001.jpg" {
		t.Errorf("listed as %+v", got)
	}
	if pending, err := a.CenterPending(); err != nil || pending != centerTools-1 {
		t.Errorf("pending = %d, %v", pending, err)
	}
}

func TestADeletedToolLeavesTheListAndStaysAway(t *testing.T) {
	a := adminApp(t)
	if err := SavePINForTest(a, "4821"); err != nil {
		t.Fatal(err)
	}
	codes := must(t)(a.AddTool("ブロア", 1, ""))
	if err := a.DeleteUnits(codes, "4821"); err != nil {
		t.Fatal(err)
	}
	if e, ok := listed(t, a)["ブロア"]; ok {
		t.Errorf("still listed: %+v", e)
	}
	if added, err := a.ImportCenter(); err != nil || added != centerTools-1 {
		t.Errorf("imported %d, %v", added, err)
	}
	if _, ok := toolsByName(t, a)["ブロア"]; ok {
		t.Error("the deleted tool came back")
	}
}

func TestAnotherPCRestoresTheSameCodesFromTheListFile(t *testing.T) {
	a := adminApp(t)
	if err := SavePINForTest(a, "4821"); err != nil {
		t.Fatal(err)
	}
	_, picture := redPNG(t)
	units := must(t)(a.AddTool("新しい工具", 3, ""))
	if err := a.DeleteUnits(units[1:2], "4821"); err != nil {
		t.Fatal(err)
	}
	codeless := must(t)(a.AddCodelessTool("試験用の粉", 1, picture))
	blower := must(t)(a.AddTool("ブロア", 1, ""))
	details := store.Details{Description: "試し切りに使う"}
	if err := a.SetToolDetails(toolsByName(t, a)["新しい工具"].ID, details); err != nil {
		t.Fatal(err)
	}
	want := codesByName(t, a)

	b := adminApp(t)
	data, err := os.ReadFile(listFile(a))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(listFile(b), data, 0o600); err != nil {
		t.Fatal(err)
	}
	// Something registered here first must not take a number that is spoken for.
	early := must(t)(b.AddTool("先に足した工具", 1, ""))[0]
	for _, code := range []string{units[0], codeless[0], blower[0]} {
		if early[2:8] == code[2:8] {
			t.Fatalf("%s took the number of %s", early, code)
		}
	}
	// The 154 tools still only listed, and the three with codes.
	if pending, err := b.CenterPending(); err != nil || pending != centerTools+2 {
		t.Errorf("pending = %d, %v", pending, err)
	}
	if added, err := b.ImportCenter(); err != nil || added != centerTools+2 {
		t.Fatalf("imported %d, %v", added, err)
	}

	got := codesByName(t, b)
	for name, codes := range want {
		if !slices.Equal(got[name], codes) {
			t.Errorf("%s: %v, want %v", name, got[name], codes)
		}
	}
	tools := toolsByName(t, b)
	if tools["試験用の粉"].HasCode || tools["新しい工具"].Details != details {
		t.Errorf("restored %+v and %+v", tools["試験用の粉"], tools["新しい工具"])
	}
	if PhotoURLForTest(b, blower[0]) == "" {
		t.Error("the picture of the list was not given back")
	}
	mirrored(t, b)
}

func TestABrokenListFileIsReportedAndLeftAlone(t *testing.T) {
	a := adminApp(t)
	if err := os.WriteFile(listFile(a), []byte("[{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := a.AddTool("ペンチ", 1, ""); err == nil || !strings.Contains(err.Error(), "center_tools.json") {
		t.Errorf("error = %v", err)
	}
	if items, err := a.Items(); err != nil || len(items) != 0 {
		t.Errorf("registered all the same: %d units, %v", len(items), err)
	}
	if data, err := os.ReadFile(listFile(a)); err != nil || string(data) != "[{" {
		t.Errorf("the file is now %q, %v", data, err)
	}
}

func TestToolsRegisteredBeforeTheFileExistedAreWrittenIntoIt(t *testing.T) {
	a := adminApp(t)
	labelled, err := StoreForTest(a).AddTool("前からある工具", 1, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := StoreForTest(a).AddTool("前からある粉", 1, false); err != nil {
		t.Fatal(err)
	}
	if err := SaveListForTest(a); err != nil {
		t.Fatal(err)
	}
	list := listed(t, a)
	if !slices.Equal(list["前からある工具"].Codes, labelled) || list["前からある工具"].Codeless || !list["前からある粉"].Codeless {
		t.Errorf("listed %+v and %+v", list["前からある工具"], list["前からある粉"])
	}
	mirrored(t, a)
}

// How many units there are is written for every tool, those not registered too.
func TestEveryToolOfTheListFileHasItsNumberOfUnits(t *testing.T) {
	a := adminApp(t)
	// A file written before every tool had its number.
	old := `[{"name": "古い書き方", "location": "", "photo": "", "details": {}}]`
	if err := os.WriteFile(listFile(a), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := SaveListForTest(a); err != nil {
		t.Fatal(err)
	}
	if got := listed(t, a)["古い書き方"].Count; got != 1 {
		t.Errorf("number = %d, want 1", got)
	}
}

func TestTheBuiltInListHasTheNumberOfEveryTool(t *testing.T) {
	data, err := os.ReadFile("../../internal/app/center_tools.json")
	if err != nil {
		t.Fatal(err)
	}
	var list []entry
	if err := json.Unmarshal(data, &list); err != nil {
		t.Fatal(err)
	}
	total := 0
	for _, e := range list {
		if e.Count < 1 {
			t.Errorf("%s has no number", e.Name)
		}
		total += e.Count
	}
	if len(list) != centerTools || total != centerUnits {
		t.Errorf("%d tools, %d units", len(list), total)
	}
}
