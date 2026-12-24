// Package due holds the date rules: loan deadlines and the daily check times.
package due

import "time"

const (
	loanDays = 3   // counted days after the day of borrowing
	maxSpan  = 400 // stops the search if every day is marked as closed
)

// DateKey is the form dates are stored and compared in.
const DateKey = "2006-01-02"

func dateOf(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

// Deadline returns the date at whose end the loan is due. The day after
// borrowing is day 1. Sundays and days for which isOff is true do not count.
func Deadline(borrowedAt time.Time, isOff func(time.Time) bool) time.Time {
	d := dateOf(borrowedAt)
	for i, counted := 0, 0; i < maxSpan && counted < loanDays; i++ {
		d = d.AddDate(0, 0, 1)
		if d.Weekday() != time.Sunday && !isOff(d) {
			counted++
		}
	}
	return d
}

// OverdueDays returns how many calendar days have passed since the deadline,
// or 0 while the loan is still within it.
func OverdueDays(borrowedAt, now time.Time, isOff func(time.Time) bool) int {
	return max(0, calendarDay(now)-calendarDay(Deadline(borrowedAt, isOff)))
}

func calendarDay(t time.Time) int {
	y, m, d := t.Date()
	return int(time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() / 86400)
}

// LatestCheckSlot returns the most recent scheduled check time (9:10 or 19:20)
// that is not after now.
func LatestCheckSlot(now time.Time) time.Time {
	today := dateOf(now)
	for _, slot := range []time.Time{
		today.Add(19*time.Hour + 20*time.Minute),
		today.Add(9*time.Hour + 10*time.Minute),
	} {
		if !now.Before(slot) {
			return slot
		}
	}
	return today.AddDate(0, 0, -1).Add(19*time.Hour + 20*time.Minute)
}
