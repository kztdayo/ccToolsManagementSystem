package store

import (
	"database/sql"
	"errors"
	"maps"
	"strings"
	"time"

	"cctools/internal/due"
)

// Kinds of days that do not count towards a deadline.
const (
	HolidayNational = "holiday"
	HolidayClosed   = "closed"
)

// Holiday is one day that does not count.
type Holiday struct {
	Date string `json:"date"` // 2006-01-02
	Type string `json:"type"`
	Name string `json:"name"`
}

// HolidayMonth returns the days of a month ("2006-01") and whether staff have
// saved that month.
func (s *Store) HolidayMonth(month string) (bool, []Holiday, error) {
	if _, err := time.Parse("2006-01", month); err != nil {
		return false, nil, errors.New("年月の指定が不正です")
	}
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM holiday_months WHERE month = ?`, month).Scan(&n); err != nil {
		return false, nil, err
	}
	days, err := queryAll(s, func(r *sql.Rows) (h Holiday, err error) {
		err = r.Scan(&h.Date, &h.Type, &h.Name)
		return
	}, `SELECT date, type, name FROM holidays WHERE date LIKE ? ORDER BY date`, month+"-%")
	return n > 0, days, err
}

// SaveHolidayMonth replaces the days of a month and marks it as registered.
func (s *Store) SaveHolidayMonth(month string, days []Holiday) error {
	if _, err := time.Parse("2006-01", month); err != nil {
		return errors.New("年月の指定が不正です")
	}
	return s.inTx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM holidays WHERE date LIKE ?`, month+"-%"); err != nil {
			return err
		}
		for _, h := range days {
			if _, err := time.Parse(due.DateKey, h.Date); err != nil || !strings.HasPrefix(h.Date, month+"-") {
				return errors.New("日付が不正です: " + h.Date)
			}
			if h.Type != HolidayNational && h.Type != HolidayClosed {
				return errors.New("種類が不正です")
			}
			if _, err := tx.Exec(`INSERT INTO holidays (date, type, name) VALUES (?, ?, ?)`,
				h.Date, h.Type, strings.TrimSpace(h.Name)); err != nil {
				return err
			}
		}
		_, err := tx.Exec(`INSERT OR IGNORE INTO holiday_months (month) VALUES (?)`, month)
		return err
	})
}

// CalendarDay is a day read from the university's calendar that does not count.
type CalendarDay struct {
	Date string `json:"date"` // 2006-01-02
	Name string `json:"name"`
}

func (s *Store) calendarDays(where string, args ...any) ([]CalendarDay, error) {
	return queryAll(s, func(r *sql.Rows) (d CalendarDay, err error) {
		err = r.Scan(&d.Date, &d.Name)
		return
	}, `SELECT date, name FROM calendar_days `+where+` ORDER BY date`, args...)
}

// SetCalendarDays replaces what was last read from the calendar, and reports
// whether that changed anything. Days marked on the screen are kept apart.
func (s *Store) SetCalendarDays(days []CalendarDay) (bool, error) {
	old, err := s.calendarDays(``)
	if err != nil {
		return false, err
	}
	had, next := map[string]string{}, map[string]string{}
	for _, d := range old {
		had[d.Date] = d.Name
	}
	for _, d := range days {
		if _, err := time.Parse(due.DateKey, d.Date); err != nil {
			return false, errors.New("日付が不正です: " + d.Date)
		}
		next[d.Date] = d.Name
	}
	if maps.Equal(had, next) {
		return false, nil
	}
	return true, s.inTx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM calendar_days`); err != nil {
			return err
		}
		for date, name := range next {
			if _, err := tx.Exec(`INSERT INTO calendar_days (date, name) VALUES (?, ?)`, date, name); err != nil {
				return err
			}
		}
		return nil
	})
}

// CalendarDays returns the days of a month ("2006-01") read from the calendar.
func (s *Store) CalendarDays(month string) ([]CalendarDay, error) {
	if _, err := time.Parse("2006-01", month); err != nil {
		return nil, errors.New("年月の指定が不正です")
	}
	return s.calendarDays(`WHERE date LIKE ?`, month+"-%")
}
