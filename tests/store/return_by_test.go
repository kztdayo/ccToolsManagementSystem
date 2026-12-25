package store_test

import (
	"testing"

	. "cctools/internal/store"
)

func TestTheDateALoanMadeTodayIsDueBy(t *testing.T) {
	s, c := newStore(t)
	c.set("2026-12-24 10:00") // a Thursday

	returnBy := func(want string) {
		t.Helper()
		if got, err := s.ReturnBy(); err != nil || got != want {
			t.Errorf("return by %q, %v; want %q", got, err, want)
		}
	}
	returnBy("2026-12-28") // Friday, Saturday, not Sunday, Monday

	if err := s.SaveHolidayMonth("2026-12", []Holiday{{Date: "2026-12-28", Type: HolidayClosed}}); err != nil {
		t.Fatal(err)
	}
	returnBy("2026-12-29")
	if _, err := s.SetCalendarDays([]CalendarDay{{Date: "2026-12-29", Name: "冬季休館"}}); err != nil {
		t.Fatal(err)
	}
	returnBy("2026-12-30")

	// It is the date that such a loan is then given.
	code := mustAdd(t, s, "ペンチ", 1)[0]
	mustBorrow(t, s, mustUser(t, s, "山田", "card1", "s26h001"), code)
	loans, err := s.OpenLoans()
	if err != nil || len(loans) != 1 || loans[0].Deadline != "2026-12-30" {
		t.Errorf("loans = %+v, %v", loans, err)
	}
}
