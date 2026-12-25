package due_test

import (
	"testing"
	"time"

	. "cctools/internal/due"
)

func at(s string) time.Time {
	v, err := time.ParseInLocation("2006-01-02 15:04", s, time.Local)
	if err != nil {
		panic(err)
	}
	return v
}

func off(days ...string) func(time.Time) bool {
	m := map[string]bool{}
	for _, d := range days {
		m[d] = true
	}
	return func(t time.Time) bool { return m[t.Format("2006-01-02")] }
}

// Plan example: borrowed Thu 12/24, Sunday 12/27 is skipped, deadline is Mon 12/28.
func TestDeadlineSkipsSunday(t *testing.T) {
	got := Deadline(at("2026-12-24 10:00"), off())
	if got.Format("2006-01-02") != "2026-12-28" {
		t.Fatalf("deadline = %s", got.Format("2006-01-02"))
	}
}

func TestDeadlineSkipsRegisteredHolidays(t *testing.T) {
	got := Deadline(at("2026-12-24 10:00"), off("2026-12-28", "2026-12-29"))
	if got.Format("2006-01-02") != "2026-12-30" {
		t.Fatalf("deadline = %s", got.Format("2006-01-02"))
	}
}

func TestOverdueStartsTheDayAfterDeadline(t *testing.T) {
	borrowed := at("2026-12-24 10:00")
	for now, want := range map[string]int{
		"2026-12-28 23:59": 0,
		"2026-12-29 00:00": 1,
		"2026-12-31 09:00": 3,
	} {
		if got := OverdueDays(borrowed, at(now), off()); got != want {
			t.Errorf("at %s: %d, want %d", now, got, want)
		}
	}
}

func TestDeadlineTerminatesWhenEveryDayIsClosed(t *testing.T) {
	got := Deadline(at("2026-12-24 10:00"), func(time.Time) bool { return true })
	if !got.After(at("2027-12-01 00:00")) {
		t.Fatalf("deadline = %s", got)
	}
}

func TestLatestCheckSlot(t *testing.T) {
	for now, want := range map[string]string{
		"2026-12-24 09:09": "2026-12-23 19:20",
		"2026-12-24 09:10": "2026-12-24 09:10",
		"2026-12-24 19:19": "2026-12-24 09:10",
		"2026-12-24 19:20": "2026-12-24 19:20",
		"2026-12-24 23:00": "2026-12-24 19:20",
	} {
		if got := LatestCheckSlot(at(now)).Format("2006-01-02 15:04"); got != want {
			t.Errorf("at %s: %s, want %s", now, got, want)
		}
	}
}
