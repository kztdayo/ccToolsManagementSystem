package store_test

import (
	"testing"

	. "cctools/internal/store"
)

var saw = Seed{
	Name:     "丸ノコ（165mm）",
	Location: "木工電動工具棚 A-1",
	Details: Details{
		Code: "CC-WD-003", RegNo: "T-003", Model: "HiKOKI C6MBYA2", Category: "電動工具",
		Shelf: "A-1", Tier: 1, Tag: "red",
		Description: "直線切断用", Aliases: "まるのこ、サーキュラーソー", Note: "館内専用",
	},
}

func onlyTool(t *testing.T, s *Store) Tool {
	t.Helper()
	tools, err := s.Tools()
	if err != nil || len(tools) != 1 {
		t.Fatalf("tools = %+v, %v", tools, err)
	}
	return tools[0]
}

func imported(t *testing.T, s *Store) int {
	t.Helper()
	added, err := s.ImportTools([]Seed{saw})
	if err != nil {
		t.Fatal(err)
	}
	return added
}

func TestImportingRegistersOneUnitWithItsDetails(t *testing.T) {
	s, _ := newStore(t)
	if added := imported(t, s); added != 1 {
		t.Errorf("added = %d", added)
	}
	got := onlyTool(t, s)
	if got.Total != 1 || got.Available != 1 || !got.HasCode {
		t.Errorf("units = %+v", got)
	}
	if got.Location != saw.Location || got.Details != saw.Details {
		t.Errorf("kept %q %+v", got.Location, got.Details)
	}
}

func TestImportingAgainAddsNothing(t *testing.T) {
	s, _ := newStore(t)
	imported(t, s)
	if added := imported(t, s); added != 0 || onlyTool(t, s).Total != 1 {
		t.Errorf("added %d, tool %+v", added, onlyTool(t, s))
	}
}

func TestImportingFillsInAToolThatHasNoDetails(t *testing.T) {
	s, _ := newStore(t)
	mustAdd(t, s, saw.Name, 2)
	if added := imported(t, s); added != 0 {
		t.Errorf("added = %d", added)
	}
	got := onlyTool(t, s)
	if got.Total != 2 || got.Details != saw.Details || got.Location != saw.Location {
		t.Errorf("tool = %+v", got)
	}
}

func TestImportingLeavesDetailsSetByHand(t *testing.T) {
	s, _ := newStore(t)
	mustAdd(t, s, saw.Name, 1)
	mine := Details{Category: "自分で決めた"}
	id := onlyTool(t, s).ID
	if err := s.SetToolDetails(id, mine); err != nil {
		t.Fatal(err)
	}
	if err := s.SetToolLocation(id, "倉庫"); err != nil {
		t.Fatal(err)
	}
	imported(t, s)
	if got := onlyTool(t, s); got.Details != mine || got.Location != "倉庫" {
		t.Errorf("tool = %+v", got)
	}
}

func TestImportingKeepsAPlaceAlreadyRecorded(t *testing.T) {
	s, _ := newStore(t)
	mustAdd(t, s, saw.Name, 1)
	if err := s.SetToolLocation(onlyTool(t, s).ID, "倉庫"); err != nil {
		t.Fatal(err)
	}
	imported(t, s)
	if got := onlyTool(t, s); got.Details != saw.Details || got.Location != "倉庫" {
		t.Errorf("tool = %+v", got)
	}
}

func TestToolsStillToImportAreCounted(t *testing.T) {
	s, _ := newStore(t)
	other := Seed{Name: "ペンチ", Details: Details{Category: "手工具"}}
	seeds := []Seed{saw, other}
	mustAdd(t, s, other.Name, 1) // registered, but without details
	for _, want := range []int{2, 0} {
		if n, err := s.Unimported(seeds); err != nil || n != want {
			t.Errorf("unimported = %d, %v, want %d", n, err, want)
		}
		if _, err := s.ImportTools(seeds); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDetailsCanBeChanged(t *testing.T) {
	s, _ := newStore(t)
	mustAdd(t, s, "ペンチ", 1)
	id := onlyTool(t, s).ID
	for _, d := range []Details{{Shelf: "C-1", Tier: 2, Tag: "green"}, {Category: " 手工具 "}, {}} {
		if err := s.SetToolDetails(id, d); err != nil {
			t.Fatal(err)
		}
		if got := onlyTool(t, s).Details; got != d {
			t.Errorf("details = %+v, want %+v", got, d)
		}
	}
	if err := s.SetToolDetails(id, Details{Tier: -1}); err == nil {
		t.Error("a negative tier was accepted")
	}
	if err := s.SetToolDetails(id+1, Details{Category: "手工具"}); err == nil {
		t.Error("an unknown tool was accepted")
	}
}

// A place picked on the screen is recorded as a location and, for a shelf, as
// the shelf of the details.
func TestImportingFillsInAToolThatOnlyHasAPlace(t *testing.T) {
	for _, c := range []struct {
		place, shelf, wantShelf string
		tier, wantTier          int
	}{
		{place: saw.Location, shelf: "A-1", wantShelf: "A-1", wantTier: 1}, // the same shelf: take its tier
		{place: "金工電動工具棚 B-1", shelf: "B-1", wantShelf: "B-1"},
		{place: "金工電動工具棚 B-1", shelf: "B-1", tier: 3, wantShelf: "B-1", wantTier: 3},
	} {
		s, _ := newStore(t)
		mustAdd(t, s, saw.Name, 1)
		id := onlyTool(t, s).ID
		if err := s.SetToolLocation(id, c.place); err != nil {
			t.Fatal(err)
		}
		if err := s.SetToolDetails(id, Details{Shelf: c.shelf, Tier: c.tier}); err != nil {
			t.Fatal(err)
		}
		if n, err := s.Unimported([]Seed{saw}); err != nil || n != 1 {
			t.Errorf("%s: unimported = %d, %v", c.place, n, err)
		}
		imported(t, s)

		want := saw.Details
		want.Shelf, want.Tier = c.wantShelf, c.wantTier
		if got := onlyTool(t, s); got.Location != c.place || got.Details != want {
			t.Errorf("%s: kept %q %+v", c.place, got.Location, got.Details)
		}
	}
}
