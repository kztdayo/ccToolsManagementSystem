package store_test

import (
	"slices"
	"testing"

	. "cctools/internal/store"
)

func TestDaysFromTheCalendarAreNotCounted(t *testing.T) {
	s, _ := newStore(t) // Thursday 2026-12-24
	code := mustAdd(t, s, "ペンチ", 1)[0]
	mustBorrow(t, s, mustUser(t, s, "利用者A", "card-a", ""), code)

	deadline := func() string {
		t.Helper()
		loans, err := s.OpenLoans()
		if err != nil || len(loans) != 1 {
			t.Fatal(loans, err)
		}
		return loans[0].Deadline
	}
	set := func(changed bool, days ...CalendarDay) {
		t.Helper()
		if got, err := s.SetCalendarDays(days); err != nil || got != changed {
			t.Fatalf("changed = %v, %v; want %v", got, err, changed)
		}
	}
	want := func(date string) {
		t.Helper()
		if got := deadline(); got != date {
			t.Errorf("deadline = %s, want %s", got, date)
		}
	}
	closed := CalendarDay{Date: "2026-12-28", Name: "休館"}

	want("2026-12-28")
	set(true, closed)
	want("2026-12-29")
	set(false, closed)

	// Each reading replaces the days: one taken off the calendar counts again.
	set(true, CalendarDay{Date: "2027-01-05", Name: "自習室開放"})
	want("2026-12-28")

	// A day marked on the screen stays, whatever the calendar says.
	if err := s.SaveHolidayMonth("2026-12", []Holiday{{Date: "2026-12-28", Type: HolidayClosed}}); err != nil {
		t.Fatal(err)
	}
	set(true, closed)
	want("2026-12-29")
	set(true)
	want("2026-12-29")
}

func TestCalendarDaysOfAMonth(t *testing.T) {
	s, _ := newStore(t)
	days := []CalendarDay{{Date: "2027-01-05", Name: "休館"}, {Date: "2026-12-31", Name: "休館"}, {Date: "2027-01-01", Name: "自習室開放"}}
	if _, err := s.SetCalendarDays(days); err != nil {
		t.Fatal(err)
	}
	got, err := s.CalendarDays("2027-01")
	if err != nil || !slices.Equal(got, []CalendarDay{days[2], days[0]}) {
		t.Fatal(got, err)
	}
	if _, err := s.CalendarDays("2027"); err == nil {
		t.Error("a year was taken as a month")
	}
}
