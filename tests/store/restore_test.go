package store_test

import (
	"slices"
	"testing"

	"cctools/internal/jan"
	"cctools/internal/store"
)

func unitCode(t *testing.T, typeNo, unitNo int) string {
	t.Helper()
	code, err := jan.Build(typeNo, unitNo)
	if err != nil {
		t.Fatal(err)
	}
	return code
}

func registeredCodes(t *testing.T, s *store.Store) []string {
	t.Helper()
	items, err := s.Items()
	if err != nil {
		t.Fatal(err)
	}
	var codes []string
	for _, it := range items {
		codes = append(codes, it.JAN)
	}
	return codes
}

func TestRestoreKeepsTheCodesAndReportsNumbersAlreadyTaken(t *testing.T) {
	s, _ := newStore(t)
	here := mustAdd(t, s, "ここの工具", 1) // tool number 1

	added, taken, err := s.RestoreTools([]store.Restored{
		{Seed: store.Seed{Name: "空き番号", Location: "棚A", Details: store.Details{Tag: store.TagNoLoan}},
			HasCode: true, Codes: []string{unitCode(t, 7, 2), unitCode(t, 7, 5)}},
		{Seed: store.Seed{Name: "使用中の番号"}, HasCode: true, Codes: []string{unitCode(t, 1, 1)}},
		{Seed: store.Seed{Name: "ここの工具"}, HasCode: true, Codes: []string{unitCode(t, 9, 1)}},
	})
	if err != nil || added != 1 || !slices.Equal(taken, []string{"使用中の番号"}) {
		t.Fatalf("added %d, taken %q, %v", added, taken, err)
	}
	want := []string{here[0], unitCode(t, 7, 2), unitCode(t, 7, 5)}
	if got := registeredCodes(t, s); !slices.Equal(got, want) {
		t.Errorf("codes = %v, want %v", got, want)
	}
	tools, err := s.Tools()
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range tools {
		if tool.Name == "空き番号" && (tool.Location != "棚A" || tool.Details.Tag != store.TagNoLoan || !tool.HasCode) {
			t.Errorf("restored %+v", tool)
		}
	}
	// Numbering goes on from what was restored.
	if got := mustAdd(t, s, "空き番号", 1); got[0] != unitCode(t, 7, 6) {
		t.Errorf("next unit = %s", got[0])
	}
	if got := mustAdd(t, s, "新しい工具", 1); got[0] != unitCode(t, 8, 1) {
		t.Errorf("next tool = %s", got[0])
	}
}

func TestRestoreRefusesCodesThatCannotBeOneTools(t *testing.T) {
	for what, codes := range map[string][]string{
		"wrong check digit": {"2000000300013"},
		"two tools":         {unitCode(t, 3, 1), unitCode(t, 4, 1)},
		"the same twice":    {unitCode(t, 3, 1), unitCode(t, 3, 1)},
	} {
		s, _ := newStore(t)
		_, _, err := s.RestoreTools([]store.Restored{
			{Seed: store.Seed{Name: "よい工具"}, HasCode: true, Codes: []string{unitCode(t, 2, 1)}},
			{Seed: store.Seed{Name: "おかしい工具"}, HasCode: true, Codes: codes},
		})
		if err == nil || len(registeredCodes(t, s)) != 0 {
			t.Errorf("%s: %v, %d units", what, err, len(registeredCodes(t, s)))
		}
	}
}

func TestReservedNumbersAreNotGivenToNewTools(t *testing.T) {
	s, _ := newStore(t)
	for _, n := range []int{12, 3} { // a lower one later changes nothing
		if err := s.ReserveTypes(n); err != nil {
			t.Fatal(err)
		}
	}
	if got := mustAdd(t, s, "ペンチ", 1); got[0] != unitCode(t, 13, 1) {
		t.Errorf("first tool = %s", got[0])
	}
}
