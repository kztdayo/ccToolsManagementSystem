package store

import (
	"database/sql"
	"slices"

	"cctools/internal/due"
)

// Overdue is what one person has kept past the deadline.
type Overdue struct {
	UserID    int64
	Name      string
	StudentNo string // "" for someone known only by their card
	Loans     []Loan
	Reminded  bool // a reminder went to them today
}

// Overdues lists the people to remind, the longest overdue first. A unit
// recorded as lost is not asked for.
func (s *Store) Overdues() ([]Overdue, error) {
	loans, err := s.OpenLoans()
	if err != nil {
		return nil, err
	}
	written, err := queryAll(s, func(r *sql.Rows) (id int64, err error) {
		err = r.Scan(&id)
		return
	}, `SELECT DISTINCT l.user_id FROM reminders r JOIN loans l ON l.id = r.loan_id
		WHERE substr(r.sent_at, 1, 10) = ?`, s.Now().Format(due.DateKey))
	if err != nil {
		return nil, err
	}
	out := []Overdue{}
	at := map[int64]int{}
	for _, l := range loans {
		if l.OverdueDays == 0 || l.Status == StatusLost {
			continue
		}
		i, seen := at[l.UserID]
		if !seen {
			i = len(out)
			at[l.UserID] = i
			out = append(out, Overdue{UserID: l.UserID, Name: l.UserName, StudentNo: l.StudentNo,
				Reminded: slices.Contains(written, l.UserID)})
		}
		out[i].Loans = append(out[i].Loans, l)
	}
	return out, nil
}

// SaveReminder records that a reminder mail named these loans.
func (s *Store) SaveReminder(loanIDs []int64) error {
	now := stamp(s.Now())
	return s.inTx(func(tx *sql.Tx) error {
		for _, id := range loanIDs {
			if _, err := tx.Exec(`INSERT INTO reminders (loan_id, sent_at) VALUES (?, ?)`, id, now); err != nil {
				return err
			}
		}
		return nil
	})
}
