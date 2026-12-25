package store_test

import (
	"testing"

	. "cctools/internal/store"
)

// overdueStore has one person past the deadline, with two units out and one
// recorded as lost, and one person who borrowed today.
func overdueStore(t *testing.T) (*Store, *clock, User) {
	t.Helper()
	s, c := newStore(t)
	late := mustUser(t, s, "利用者A", "card-a", "S001")
	punctual := mustUser(t, s, "利用者B", "card-b", "S002")
	pliers := mustAdd(t, s, "ペンチ", 3)
	c.set("2026-12-18 10:00")
	mustBorrow(t, s, late, pliers[0], pliers[1])
	mustBorrow(t, s, late, mustAdd(t, s, "きり", 1)...)
	c.set("2026-12-24 10:00")
	mustBorrow(t, s, punctual, pliers[2])
	if err := s.SetItemStatus(pliers[1], StatusLost); err != nil {
		t.Fatal(err)
	}
	return s, c, late
}

func TestOverduesAreThePeoplePastTheDeadline(t *testing.T) {
	s, _, late := overdueStore(t)
	list, err := s.Overdues()
	if err != nil || len(list) != 1 {
		t.Fatalf("overdues = %+v, %v", list, err)
	}
	got := list[0]
	if got.UserID != late.ID || got.Name != "利用者A" || got.StudentNo != "S001" || got.Reminded {
		t.Errorf("person = %+v", got)
	}
	if len(got.Loans) != 2 || got.Loans[0].Deadline != "2026-12-22" {
		t.Errorf("the lost unit is not asked for: %+v", got.Loans)
	}
}

func TestAReminderShowsOnItsLoansAndCountsForThatDay(t *testing.T) {
	s, c, _ := overdueStore(t)
	list, err := s.Overdues()
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for _, l := range list[0].Loans {
		ids = append(ids, l.ID)
	}
	if err := s.SaveReminder(ids); err != nil {
		t.Fatal(err)
	}

	if list, err = s.Overdues(); err != nil || !list[0].Reminded {
		t.Errorf("today: %+v, %v", list, err)
	}
	loans, err := s.OpenLoans()
	if err != nil {
		t.Fatal(err)
	}
	reminded := 0
	for _, l := range loans {
		if l.RemindedAt == StampForTest(c.t) {
			reminded++
		} else if l.RemindedAt != "" {
			t.Errorf("reminded at %q", l.RemindedAt)
		}
	}
	if reminded != 2 {
		t.Errorf("%d loans show the reminder, want 2", reminded)
	}
	c.set("2026-12-25 09:00")
	if list, err = s.Overdues(); err != nil || list[0].Reminded {
		t.Errorf("the next day: %+v, %v", list, err)
	}
}
