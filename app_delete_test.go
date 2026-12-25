package main

import "testing"

func TestDeletingFromTheToolListNeedsThePassword(t *testing.T) {
	a := adminApp(t)
	a.admin = false // the tool list itself is open without it
	if err := a.savePIN("4821"); err != nil {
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
		if err := a.DeleteUnits(codes[:2], pin); err != errBadPIN || units() != 3 {
			t.Errorf("password %q: %v, %d units", pin, err, units())
		}
	}
	if err := a.DeleteUnits(codes[:2], "4821"); err != nil || units() != 1 {
		t.Fatalf("delete: %v, %d units", err, units())
	}
	if _, err := a.Loans(); err != errNotAdmin {
		t.Errorf("deleting opened the guarded screens: %v", err)
	}
	if _, err := a.LabelPages(codes[:1]); err == nil {
		t.Error("made a label for a deleted unit")
	}
	a.unlocked = false
	if err := a.DeleteUnits(codes[2:], "4821"); err != errLocked {
		t.Errorf("locked: %v", err)
	}
}
