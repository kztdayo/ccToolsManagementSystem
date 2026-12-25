package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"time"

	"cctools/internal/due"
)

// Check kinds and results.
const (
	KindAuto  = "auto"  // the 9:10 and 19:20 check
	KindShelf = "shelf" // a shelf count by staff

	ResultAllBack  = "all"
	ResultOut      = "out"
	ResultOverdue  = "overdue"
	ResultMismatch = "mismatch"
)

// A check that runs this long after its time is recorded as late.
const lateAfter = 5 * time.Minute

// Check is one recorded check.
type Check struct {
	ID          int64           `json:"id"`
	Kind        string          `json:"kind"`
	CheckedAt   string          `json:"checkedAt"`
	ScheduledAt string          `json:"scheduledAt"`
	Late        bool            `json:"late"`
	Result      string          `json:"result"`
	Loans       []Loan          `json:"loans"`
	Mismatches  []ShelfMismatch `json:"mismatches"`
}

// Shelf is what should be on one shelf right now.
type Shelf struct {
	Location string      `json:"location"`
	Expected int         `json:"expected"`
	Tools    []ShelfTool `json:"tools"`
}

// ShelfTool is the expected count of one tool on a shelf.
type ShelfTool struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// ShelfMismatch is a shelf whose count did not match.
type ShelfMismatch struct {
	Location string `json:"location"`
	Expected int    `json:"expected"`
	Actual   int    `json:"actual"`
}

// RunDueCheck records the latest scheduled check if it has not run yet, and
// reports whether it did. After the PC was off, only that latest one runs.
func (s *Store) RunDueCheck() (bool, error) {
	now := s.Now()
	slot := due.LatestCheckSlot(now)

	var items, done int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM live_items`).Scan(&items); err != nil {
		return false, err
	}
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM checks WHERE kind = ? AND scheduled_at = ?`,
		KindAuto, stamp(slot)).Scan(&done); err != nil {
		return false, err
	}
	if items == 0 || done > 0 {
		return false, nil
	}

	loans, err := s.OpenLoans()
	if err != nil {
		return false, err
	}
	result := ResultAllBack
	if len(loans) > 0 {
		result = ResultOut
		if loans[0].OverdueDays > 0 {
			result = ResultOverdue
		}
	}
	detail, err := json.Marshal(loans)
	if err != nil {
		return false, err
	}
	_, err = s.db.Exec(`INSERT INTO checks (kind, checked_at, scheduled_at, late, result, detail) VALUES (?, ?, ?, ?, ?, ?)`,
		KindAuto, stamp(now), stamp(slot), now.Sub(slot) > lateAfter, result, string(detail))
	return err == nil, err
}

// Checks returns the most recent checks, newest first.
func (s *Store) Checks(limit int) ([]Check, error) {
	return queryAll(s, func(r *sql.Rows) (Check, error) {
		c := Check{Loans: []Loan{}, Mismatches: []ShelfMismatch{}}
		var detail string
		if err := r.Scan(&c.ID, &c.Kind, &c.CheckedAt, &c.ScheduledAt, &c.Late, &c.Result, &detail); err != nil {
			return c, err
		}
		var into any = &c.Loans
		if c.Kind == KindShelf {
			into = &c.Mismatches
		}
		return c, json.Unmarshal([]byte(detail), into)
	}, `SELECT id, kind, checked_at, scheduled_at, late, result, detail FROM checks ORDER BY id DESC LIMIT ?`, limit)
}

// Shelves lists, per location, what should be there.
func (s *Store) Shelves() ([]Shelf, error) {
	tools, err := s.Tools()
	if err != nil {
		return nil, err
	}
	byPlace := map[string]*Shelf{}
	for _, t := range tools {
		if t.Total == 0 {
			continue
		}
		shelf := byPlace[t.Location]
		if shelf == nil {
			shelf = &Shelf{Location: t.Location, Tools: []ShelfTool{}}
			byPlace[t.Location] = shelf
		}
		shelf.Expected += t.Available
		shelf.Tools = append(shelf.Tools, ShelfTool{Name: t.Name, Count: t.Available})
	}
	out := []Shelf{}
	for _, place := range slices.Sorted(maps.Keys(byPlace)) {
		out = append(out, *byPlace[place])
	}
	return out, nil
}

// SaveShelfCount compares the counted numbers with the expected ones and records
// the shelves that differ.
func (s *Store) SaveShelfCount(counts map[string]int) ([]ShelfMismatch, error) {
	shelves, err := s.Shelves()
	if err != nil {
		return nil, err
	}
	miss := []ShelfMismatch{}
	matched := 0
	for _, shelf := range shelves {
		actual, counted := counts[shelf.Location]
		if !counted {
			continue
		}
		matched++
		if actual < 0 {
			return nil, errors.New("個数は0以上で入力してください")
		}
		if actual != shelf.Expected {
			miss = append(miss, ShelfMismatch{Location: shelf.Location, Expected: shelf.Expected, Actual: actual})
		}
	}
	if matched != len(counts) {
		return nil, errors.New("置き場所が変わっています。画面を開き直してください")
	}
	if len(miss) == 0 {
		return miss, nil
	}
	detail, err := json.Marshal(miss)
	if err != nil {
		return nil, err
	}
	_, err = s.db.Exec(`INSERT INTO checks (kind, checked_at, result, detail) VALUES (?, ?, ?, ?)`,
		KindShelf, stamp(s.Now()), ResultMismatch, string(detail))
	return miss, err
}
