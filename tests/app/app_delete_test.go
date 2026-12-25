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
