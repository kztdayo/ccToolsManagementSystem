package app_test

import (
	"testing"

	. "cctools/internal/app"
)

func TestDeletingFromTheToolListNeedsThePassword(t *testing.T) {
	a := adminApp(t)
	SetAdminForTest(a, false) // the tool list itself is open without it
	if err := SavePINForTest(a, "4821"); err != nil {
		t.Fatal(err)
	}
	codes := must(t)(a.AddTool("ペンチ", 3, ""))
	units := func() int {
		t.Helper()
		items, err := a.Items()
		if err != nil {
			t.Fatal(err)
		}
		return len(items)
	}

	for _, pin := range []string{"0000", ""} {
		if err := a.DeleteUnits(codes[:2], pin); err != ErrBadPINForTest || units() != 3 {
			t.Errorf("password %q: %v, %d units", pin, err, units())
		}
	}
	if err := a.DeleteUnits(codes[:2], "4821"); err != nil || units() != 1 {
		t.Fatalf("delete: %v, %d units", err, units())
	}
	if _, err := a.Loans(); err != ErrNotAdminForTest {
		t.Errorf("deleting opened the guarded screens: %v", err)
	}
	if _, err := a.ExportCodeExcelOf(codes[:1]); err == nil {
		t.Error("put a deleted unit in the label data")
	}
	SetUnlockedForTest(a, false)
	if err := a.DeleteUnits(codes[2:], "4821"); err != ErrLockedForTest {
		t.Errorf("locked: %v", err)
	}
}

func TestADeletedUnitLosesItsPicture(t *testing.T) {
	a := adminApp(t)
	if err := SavePINForTest(a, "4821"); err != nil {
		t.Fatal(err)
	}
	_, url := redPNG(t)
	codes := must(t)(a.AddTool("確認用レンチ", 2, url))

	if err := a.DeleteUnits(codes, "0000"); err != ErrBadPINForTest || PhotoURLForTest(a, codes[0]) == "" {
		t.Fatalf("wrong password: %v, picture %q", err, PhotoURLForTest(a, codes[0]))
	}
	if err := a.DeleteUnits(codes[:1], "4821"); err != nil {
		t.Fatal(err)
	}
	if PhotoURLForTest(a, codes[0]) != "" {
		t.Error("the picture of the deleted unit is left")
	}
	if PhotoURLForTest(a, codes[1]) == "" {
		t.Error("the picture of the other unit is gone")
	}
}
