package store_test

import (
	"slices"
	"strings"
	"testing"

	. "cctools/internal/store"
)

func mustDelete(t *testing.T, s *Store, codes ...string) {
	t.Helper()
	if err := s.DeleteUnits(codes); err != nil {
		t.Fatal(err)
	}
}

func unitCodes(t *testing.T, s *Store) []string {
	t.Helper()
	items, err := s.Items()
	if err != nil {
		t.Fatal(err)
	}
	codes := []string{}
	for _, it := range items {
		codes = append(codes, it.JAN)
	}
	return codes
}

func TestADeletedUnitLeavesTheLists(t *testing.T) {
	s, _ := newStore(t)
	jans := mustAdd(t, s, "ペンチ", 2)
	mustDelete(t, s, jans[0])

	if got := unitCodes(t, s); !slices.Equal(got, jans[1:]) {
		t.Errorf("units = %v", got)
	}
	if got := onlyTool(t, s); got.Total != 1 || got.Available != 1 {
		t.Errorf("tool = %+v", got)
	}
	public, err := s.PublicStatus()
	if err != nil || len(public) != 1 || public[0].Total != 1 {
		t.Errorf("public = %+v, %v", public, err)
	}
	if _, found, err := s.Item(jans[0]); err != nil || found {
		t.Errorf("still found: %v", err)
	}
	for _, scan := range []func(string) (ScanResult, error){s.ScanIdle, s.ScanBorrow} {
		if r, err := scan(jans[0]); err != nil || r.Kind != ScanUnknown {
			t.Errorf("scan = %+v, %v", r, err)
		}
	}
}

func TestADeletedUnitCannotBeLentOrChanged(t *testing.T) {
	s, _ := newStore(t)
	u := mustUser(t, s, "山田", "CARD1", "S001")
	jans := mustAdd(t, s, "ペンチ", 2)
	mustDelete(t, s, jans[0])

	if err := s.Borrow(jans, u.ID, MethodCard); err == nil {
		t.Error("lent a deleted unit")
	}
	if status(t, s, jans[1]) != StatusStock {
		t.Error("lent the other unit of a refused list")
	}
	if err := s.SetItemStatus(jans[0], StatusRepair); err == nil {
		t.Error("changed a deleted unit")
	}
	if err := s.DeleteUnits(jans[:1]); err == nil {
		t.Error("deleted it twice")
	}
}

func TestAUnitThatHasNotComeBackCannotBeDeleted(t *testing.T) {
	s, _ := newStore(t)
	u := mustUser(t, s, "山田", "CARD1", "S001")
	jans := mustAdd(t, s, "ペンチ", 2)
	mustBorrow(t, s, u, jans[1])

	refused := func(when string) {
		t.Helper()
		// Both or neither: the unit on the shelf stays too.
		err := s.DeleteUnits(jans)
		if err == nil || !strings.Contains(err.Error(), "返却") {
			t.Errorf("%s: %v", when, err)
		}
		if got := unitCodes(t, s); !slices.Equal(got, jans) {
			t.Errorf("%s: units = %v", when, got)
		}
	}
	refused("on loan")
	if err := s.SetItemStatus(jans[1], StatusLost); err != nil {
		t.Fatal(err)
	}
	refused("lost while on loan") // it stays on the daily check

	if _, _, err := s.Return(jans[1]); err != nil {
		t.Fatal(err)
	}
	mustDelete(t, s, jans...)
}

func TestDeletingKeepsTheLendingHistory(t *testing.T) {
	s, _ := newStore(t)
	u := mustUser(t, s, "山田", "CARD1", "S001")
	jans := mustAdd(t, s, "ペンチ", 1)
	mustBorrow(t, s, u, jans[0])
	loan, prev, err := s.Return(jans[0])
	if err != nil {
		t.Fatal(err)
	}
	mustDelete(t, s, jans[0])

	var out strings.Builder
	if err := s.WriteCSV(&out); err != nil || !strings.Contains(out.String(), jans[0]) {
		t.Errorf("history = %q, %v", out.String(), err)
	}
	if err := s.UndoReturn(loan.ID, prev); err == nil {
		t.Error("lent a deleted unit again by undoing its return")
	}
}

func TestACodeOfADeletedUnitIsNotGivenOutAgain(t *testing.T) {
	s, _ := newStore(t)
	jans := mustAdd(t, s, "ペンチ", 2)
	mustDelete(t, s, jans[1])
	if next := mustAdd(t, s, "ペンチ", 1); slices.Contains(jans, next[0]) {
		t.Errorf("reused %s", next[0])
	}
}

func TestAToolWithNoUnitsIsGoneAndCanBeRegisteredAgain(t *testing.T) {
	s, _ := newStore(t)
	jans := mustAdd(t, s, "ペンチ", 1)
	kept := Details{Shelf: "C-1", Tier: 2}
	if err := s.SetToolDetails(onlyTool(t, s).ID, kept); err != nil {
		t.Fatal(err)
	}
	mustDelete(t, s, jans[0])

	if tools, err := s.Tools(); err != nil || len(tools) != 0 {
		t.Errorf("tools = %+v, %v", tools, err)
	}
	if ran, err := s.RunDueCheck(); err != nil || ran {
		t.Errorf("daily check with no tools: %v %v", ran, err)
	}
	// Nothing of it is left to have a label, so this may change.
	if _, err := s.AddTool("ペンチ", 1, false); err != nil {
		t.Fatal(err)
	}
	if got := onlyTool(t, s); got.HasCode || got.Total != 1 || got.Details != kept {
		t.Errorf("tool = %+v", got)
	}
	if _, err := s.AddTool("ペンチ", 1, true); err == nil {
		t.Error("changed the kind of a tool that still has units")
	}
}

func TestImportingDoesNotBringBackADeletedTool(t *testing.T) {
	s, _ := newStore(t)
	bare := Seed{Name: "ペンチ", Details: Details{Category: "手工具"}}
	jans := mustAdd(t, s, bare.Name, 1) // registered without details
	imported(t, s)
	mustDelete(t, s, append(jans, unitCodes(t, s)[1:]...)...)

	seeds := []Seed{saw, bare}
	if n, err := s.Unimported(seeds); err != nil || n != 0 {
		t.Errorf("unimported = %d, %v", n, err)
	}
	if added, err := s.ImportTools(seeds); err != nil || added != 0 {
		t.Errorf("added = %d, %v", added, err)
	}
	if got := unitCodes(t, s); len(got) != 0 {
		t.Errorf("units = %v", got)
	}
}
