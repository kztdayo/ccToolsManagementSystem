package store

import (
	"cmp"
	"database/sql"
	"errors"
	"slices"
	"time"

	"cctools/internal/due"
)

// How the borrower was identified.
const (
	MethodCard   = "card"
	MethodManual = "manual"
)

// Loan is one lending of one unit. Times are RFC 3339 strings.
type Loan struct {
	ID          int64  `json:"id"`
	JAN         string `json:"jan"`
	ToolID      int64  `json:"toolId"`
	ToolName    string `json:"toolName"`
	UserName    string `json:"userName"`
	BorrowedAt  string `json:"borrowedAt"`
	Method      string `json:"method"`
	Status      string `json:"status"` // state of the unit
	Deadline    string `json:"deadline"`
	OverdueDays int    `json:"overdueDays"`
	RemindedAt  string `json:"remindedAt"` // last reminder mail about it
	UserID      int64  `json:"userId"`
	StudentNo   string `json:"-"`
}

var overdueDays = due.OverdueDays

func (s *Store) offDays() (func(time.Time) bool, error) {
	days, err := queryAll(s, func(r *sql.Rows) (d string, err error) {
		err = r.Scan(&d)
		return
	}, `SELECT date FROM holidays UNION SELECT date FROM calendar_days`)
	if err != nil {
		return nil, err
	}
	set := make(map[string]bool, len(days))
	for _, d := range days {
		set[d] = true
	}
	return func(t time.Time) bool { return set[t.Format(due.DateKey)] }, nil
}

// ReturnBy is the date (2006-01-02) by whose end a loan made now is due.
func (s *Store) ReturnBy() (string, error) {
	isOff, err := s.offDays()
	if err != nil {
		return "", err
	}
	return due.Deadline(s.Now(), isOff).Format(due.DateKey), nil
}

func (s *Store) loans(where string, args ...any) ([]Loan, error) {
	isOff, err := s.offDays()
	if err != nil {
		return nil, err
	}
	now := s.Now()
	return queryAll(s, func(r *sql.Rows) (Loan, error) {
		var l Loan
		if err := r.Scan(&l.ID, &l.JAN, &l.ToolID, &l.ToolName, &l.UserName, &l.BorrowedAt, &l.Method, &l.Status,
			&l.UserID, &l.StudentNo, &l.RemindedAt); err != nil {
			return l, err
		}
		t, err := parseStamp(l.BorrowedAt)
		if err != nil {
			return l, err
		}
		l.Deadline = due.Deadline(t, isOff).Format(due.DateKey)
		l.OverdueDays = overdueDays(t, now, isOff)
		return l, nil
	}, `SELECT l.id, l.jan, t.id, t.name, u.name, l.borrowed_at, l.method, i.status,
			u.id, COALESCE(u.student_no, ''),
			COALESCE((SELECT MAX(sent_at) FROM reminders r WHERE r.loan_id = l.id), '')
		FROM loans l
		JOIN items i ON i.jan = l.jan
		JOIN tools t ON t.id = i.tool_id
		JOIN users u ON u.id = l.user_id
		`+where, args...)
}

// OpenLoans lists what has not come back, the most overdue first.
func (s *Store) OpenLoans() ([]Loan, error) {
	list, err := s.loans(`WHERE l.returned_at IS NULL ORDER BY l.id`)
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(list, func(a, b Loan) int {
		return cmp.Or(cmp.Compare(b.OverdueDays, a.OverdueDays), cmp.Compare(a.BorrowedAt, b.BorrowedAt))
	})
	return list, nil
}

// Borrow lends every listed unit to one user, or none of them.
func (s *Store) Borrow(codes []string, userID int64, method string) error {
	if len(codes) == 0 {
		return errors.New("工具が選ばれていません")
	}
	if method != MethodCard && method != MethodManual {
		return errors.New("入力方法が不正です")
	}
	now := stamp(s.Now())
	return s.inTx(func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM users WHERE id = ?`, userID).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return errors.New("利用者が登録されていません")
		}
		for _, code := range codes {
			// The status condition also rejects a code listed twice.
			res, err := tx.Exec(`UPDATE items SET status = ? WHERE status = ?
				AND jan IN (SELECT jan FROM live_items WHERE jan = ?)
				AND tool_id NOT IN (SELECT tool_id FROM tool_details WHERE tag = ?)`,
				StatusLoaned, StatusStock, code, TagNoLoan)
			if err != nil {
				return err
			}
			if n, err := res.RowsAffected(); err != nil || n != 1 {
				return errors.New("貸し出せない工具が含まれています: " + code)
			}
			if _, err := tx.Exec(`INSERT INTO loans (jan, user_id, borrowed_at, method) VALUES (?, ?, ?, ?)`,
				code, userID, now, method); err != nil {
				return err
			}
		}
		return nil
	})
}

// ReturnLoan closes an open loan. It reports the state the unit was in, so that
// the return can be undone.
func (s *Store) ReturnLoan(loanID int64) (Loan, string, error) {
	list, err := s.loans(`WHERE l.id = ? AND l.returned_at IS NULL`, loanID)
	if err != nil {
		return Loan{}, "", err
	}
	if len(list) == 0 {
		return Loan{}, "", errors.New("貸出中ではありません")
	}
	loan := list[0]
	err = s.inTx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`UPDATE loans SET returned_at = ? WHERE id = ?`, stamp(s.Now()), loanID); err != nil {
			return err
		}
		_, err := tx.Exec(`UPDATE items SET status = ? WHERE jan = ?`, StatusStock, loan.JAN)
		return err
	})
	return loan, loan.Status, err
}

// Return closes the open loan of a unit.
func (s *Store) Return(code string) (Loan, string, error) {
	var id int64
	err := s.db.QueryRow(`SELECT id FROM loans WHERE jan = ? AND returned_at IS NULL`, code).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return Loan{}, "", errors.New("貸出中ではありません")
	}
	if err != nil {
		return Loan{}, "", err
	}
	return s.ReturnLoan(id)
}

// UndoReturn reopens a loan that was just closed by mistake.
func (s *Store) UndoReturn(loanID int64, prevStatus string) error {
	if prevStatus != StatusLoaned && prevStatus != StatusLost {
		return errors.New("取り消せません")
	}
	return s.inTx(func(tx *sql.Tx) error {
		// Only the newest loan of a unit that is still on the shelf can reopen.
		res, err := tx.Exec(`UPDATE loans SET returned_at = NULL
			WHERE id = ? AND returned_at IS NOT NULL
			AND id = (SELECT MAX(id) FROM loans l2 WHERE l2.jan = loans.jan)
			AND (SELECT status FROM live_items i WHERE i.jan = loans.jan) = ?`, loanID, StatusStock)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n != 1 {
			return errors.New("この返却は取り消せません")
		}
		_, err = tx.Exec(`UPDATE items SET status = ? WHERE jan = (SELECT jan FROM loans WHERE id = ?)`, prevStatus, loanID)
		return err
	})
}
