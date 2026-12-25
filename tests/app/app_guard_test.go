package app_test

import (
	"testing"

	. "cctools/internal/app"
)

func TestOnlyTheLoanListAndTheAdminScreenNeedTheSecondPassword(t *testing.T) {
	// The check board looks for the user database; keep a real one out of it.
	t.Setenv("CCTOOLS_USER_DB", "")
	t.Setenv("OSUCCGATE_DB_PATH", "")
	a := adminApp(t)
	SetAdminForTest(a, false) // unlocked at start-up, no second password

	for name, run := range map[string]func() error{
		"new tool":  func() error { _, err := a.AddTool("ペンチ", 1, ""); return err },
		"tool list": func() error { _, err := a.Items(); return err },
		"check":     func() error { _, err := a.CheckBoard(); return err },
		"holidays":  func() error { _, err := a.HolidayMonth("2026-12"); return err },
	} {
		if err := run(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, run := range map[string]func() error{
		"loans":    func() error { _, err := a.Loans(); return err },
		"settings": func() error { _, err := a.Settings(); return err },
		"password": func() error { return a.ChangePIN("1234") },
		"export":   func() error { _, err := a.ExportCSV(); return err },
		"codes":    func() error { _, err := a.ExportCodeCSV(); return err },
		"excel":    func() error { _, err := a.ExportCodeExcel(); return err },
	} {
		if err := run(); err != ErrNotAdminForTest {
			t.Errorf("%s: %v, want %v", name, err, ErrNotAdminForTest)
		}
	}
}
