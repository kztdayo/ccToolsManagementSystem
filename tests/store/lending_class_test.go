package store_test

import (
	"strings"
	"testing"

	. "cctools/internal/store"
)

// classed registers one labelled unit of a tool of that lending class.
func classed(t *testing.T, s *Store, name, tag, note string) string {
	t.Helper()
	code := mustAdd(t, s, name, 1)[0]
	it, ok, err := s.Item(code)
	if err != nil || !ok {
		t.Fatalf("Item(%s): ok=%v err=%v", code, ok, err)
	}
	if err := s.SetToolDetails(it.ToolID, Details{Tag: tag, Note: note}); err != nil {
		t.Fatal(err)
	}
	return code
}

func TestAToolThatIsNotForLoanCannotBeBorrowed(t *testing.T) {
	s, _ := newStore(t)
	code := classed(t, s, "卓上チップソーカッター", TagNoLoan, "")
	plain := mustAdd(t, s, "ペンチ", 1)[0]
	u := mustUser(t, s, "山田", "card1", "s26h001")

	for screen, scan := range map[string]func(string) (ScanResult, error){"idle": s.ScanIdle, "borrow": s.ScanBorrow} {
		r, err := scan(code)
		if err != nil || r.Kind != ScanBlocked || !strings.Contains(r.Message, "貸出不可") {
			t.Errorf("%s: %+v, %v", screen, r, err)
		}
	}
	// Nothing is lent when one of the units is not for loan.
	if err := s.Borrow([]string{plain, code}, u.ID, MethodCard); err == nil {
		t.Error("it was lent")
	}
	if status(t, s, code) != StatusStock || status(t, s, plain) != StatusStock {
		t.Error("something left the shelf")
	}
	it, _, err := s.Item(code)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.PickStock(it.ToolID, nil); err == nil {
		t.Error("it was picked from the checklist")
	}
}

// A class changed while a unit is out must not keep it from coming back.
func TestAToolThatIsNotForLoanCanStillBeReturned(t *testing.T) {
	s, _ := newStore(t)
	code := classed(t, s, "丸ノコ", TagFree, "")
	u := mustUser(t, s, "山田", "card1", "s26h001")
	mustBorrow(t, s, u, code)
	it, _, err := s.Item(code)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetToolDetails(it.ToolID, Details{Tag: TagNoLoan}); err != nil {
		t.Fatal(err)
	}
	if r, err := s.ScanIdle(code); err != nil || r.Kind != ScanReturned {
		t.Errorf("%+v, %v", r, err)
	}
}

func TestTheBorrowerIsToldWhatALendingClassAsks(t *testing.T) {
	s, _ := newStore(t)
	for i, c := range []struct {
		tag, note string
		want      []string // parts of the notice; none means no notice
	}{
		{tag: TagFree},
		{tag: ""},
		{tag: TagFree, note: "安全講習の受講が必要です", want: []string{"安全講習の受講が必要です"}},
		{tag: TagLimited, want: []string{"プロジェクト・卒研者のみ", "貸し出し願"}},
		{tag: TagAsk, note: "油圧機器", want: []string{"要相談", "油圧機器"}},
	} {
		code := classed(t, s, "工具"+string(rune('A'+i)), c.tag, c.note)
		r, err := s.ScanIdle(code)
		if err != nil || r.Kind != ScanBorrowable {
			t.Fatalf("%+v: %+v, %v", c, r, err)
		}
		if len(c.want) == 0 && r.Item.Notice != "" {
			t.Errorf("%+v: notice %q", c, r.Item.Notice)
		}
		for _, part := range c.want {
			if !strings.Contains(r.Item.Notice, part) {
				t.Errorf("%+v: notice %q lacks %q", c, r.Item.Notice, part)
			}
		}
		if r.Item.Tag != c.tag {
			t.Errorf("tag = %q, want %q", r.Item.Tag, c.tag)
		}
	}
}

func TestTheChecklistDoesNotOfferToolsThatAreNotForLoan(t *testing.T) {
	s, _ := newStore(t)
	for _, name := range []string{"チョーク", "分度器"} {
		if _, err := s.AddTool(name, 1, false); err != nil {
			t.Fatal(err)
		}
	}
	tools, err := s.Tools()
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range tools {
		if tool.Name == "分度器" {
			if err := s.SetToolDetails(tool.ID, Details{Tag: TagNoLoan}); err != nil {
				t.Fatal(err)
			}
		}
	}
	list, err := s.CodelessTools()
	if err != nil || len(list) != 1 || list[0].Tool.Name != "チョーク" {
		t.Errorf("checklist = %+v, %v", list, err)
	}
}

func TestTheWebPageSaysWhatIsNotForLoan(t *testing.T) {
	s, _ := newStore(t)
	classed(t, s, "分度器", TagNoLoan, "")
	classed(t, s, "雲形定規", TagFree, "")
	got, err := s.PublicStatus()
	if err != nil {
		t.Fatal(err)
	}
	want := []PublicTool{
		{Name: "分度器", Available: 0, Total: 1, NoLoan: true},
		{Name: "雲形定規", Available: 1, Total: 1},
	}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("status = %+v, want %+v", got, want)
	}
}

func TestImportingRegistersAsManyUnitsAsThereAre(t *testing.T) {
	s, _ := newStore(t)
	added, err := s.ImportTools([]Seed{{Name: "トルクレンチ", Count: 4, Details: Details{Tag: TagLimited}}})
	if err != nil || added != 1 {
		t.Fatalf("added = %d, %v", added, err)
	}
	if got := onlyTool(t, s); got.Total != 4 {
		t.Errorf("units = %d", got.Total)
	}
}
