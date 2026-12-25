package store

import (
	"database/sql"
	"errors"
	"strings"
)

// The lending classes of a tool, named by the colour of the mark on the screens.
const (
	TagFree    = "green"  // anyone may borrow it
	TagLimited = "yellow" // only projects and thesis students
	TagNoLoan  = "red"    // it stays in the center
	TagAsk     = "blue"   // ask the staff first
)

// Details is what the tool list shows about a tool besides its name: the
// fields of docs/kougu7.html. A tool may have none of them.
type Details struct {
	Code        string `json:"code"`  // 管理番号
	RegNo       string `json:"regNo"` // 登録番号
	Model       string `json:"model"`
	Category    string `json:"category"`
	Shelf       string `json:"shelf"` // a shelf of the floor map
	Tier        int    `json:"tier"`  // 1 is the lowest; 0 is not set
	Tag         string `json:"tag"`   // lending class
	Description string `json:"description"`
	Aliases     string `json:"aliases"`
	Note        string `json:"note"` // lending rule of this tool
}

// notice is what the borrower of a unit is told: what its class asks for, then
// the rule of that tool. A tool that is not for loan is never borrowed, so its
// class adds nothing here.
func notice(tag, note string) string {
	var parts []string
	switch tag {
	case TagLimited:
		parts = append(parts, "プロジェクト・卒研者のみ。貸し出し願を確認してください")
	case TagAsk:
		parts = append(parts, "要相談。職員に確認してください")
	}
	if note != "" {
		parts = append(parts, note)
	}
	return strings.Join(parts, "／")
}

// Seed is one tool for ImportTools.
type Seed struct {
	Name     string  `json:"name"`
	Location string  `json:"location"`
	Count    int     `json:"count,omitempty"` // units there are; 0 means one
	Details  Details `json:"details"`
}

func setDetails(tx *sql.Tx, toolID int64, d Details) error {
	if d == (Details{}) {
		_, err := tx.Exec(`DELETE FROM tool_details WHERE tool_id = ?`, toolID)
		return err
	}
	_, err := tx.Exec(`INSERT OR REPLACE INTO tool_details
		(tool_id, code, reg_no, model, category, shelf, tier, tag, description, aliases, note)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		toolID, d.Code, d.RegNo, d.Model, d.Category, d.Shelf, d.Tier, d.Tag, d.Description, d.Aliases, d.Note)
	return err
}

// SetToolDetails replaces the details of a tool.
func (s *Store) SetToolDetails(toolID int64, d Details) error {
	if d.Tier < 0 {
		return errors.New("段は1以上で入力してください")
	}
	return s.inTx(func(tx *sql.Tx) error {
		var found int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM tools WHERE id = ?`, toolID).Scan(&found); err != nil {
			return err
		}
		if found == 0 {
			return errors.New("登録されていない工具です")
		}
		return setDetails(tx, toolID, d)
	})
}

// A tool is done with when it has details besides the shelf it was put on, or
// when all its units were deleted and it must not come back.
const seedDone = `(EXISTS (SELECT 1 FROM tool_details d WHERE d.tool_id = t.id
		AND d.code || d.reg_no || d.model || d.category || d.tag || d.description || d.aliases || d.note <> '')
	OR NOT EXISTS (SELECT 1 FROM live_items i WHERE i.tool_id = t.id))`

// Unimported counts the seeds that ImportTools would still act on: the names
// that are not registered, or are registered without details of their own.
func (s *Store) Unimported(seeds []Seed) (int, error) {
	count := 0
	for _, seed := range seeds {
		var done int
		err := s.db.QueryRow(`SELECT COUNT(*) FROM tools t WHERE t.name = ? AND `+seedDone, seed.Name).Scan(&done)
		if err != nil {
			return 0, err
		}
		if done == 0 {
			count++
		}
	}
	return count, nil
}

// ImportTools registers one unit of each seed whose name is not registered, and
// fills in a tool of that name that has no details of its own. What was already
// recorded stays. It returns the number of tools it registered.
func (s *Store) ImportTools(seeds []Seed) (int, error) {
	added := 0
	err := s.inTx(func(tx *sql.Tx) error {
		for _, seed := range seeds {
			var id int64
			var done bool
			find := func() error {
				return tx.QueryRow(`SELECT t.id, `+seedDone+` FROM tools t WHERE t.name = ?`, seed.Name).Scan(&id, &done)
			}
			err := find()
			if errors.Is(err, sql.ErrNoRows) {
				if _, err := addUnits(tx, seed.Name, max(seed.Count, 1), true); err != nil {
					return err
				}
				added++
				err = find()
			}
			if err != nil {
				return err
			}
			if done {
				continue
			}
			details := seed.Details
			var shelf string
			var tier int
			err = tx.QueryRow(`SELECT shelf, tier FROM tool_details WHERE tool_id = ?`, id).Scan(&shelf, &tier)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			// The shelf or the tier already chosen for it stays.
			if shelf != "" && (shelf != details.Shelf || tier > 0) {
				details.Shelf, details.Tier = shelf, tier
			}
			if err := setDetails(tx, id, details); err != nil {
				return err
			}
			if _, err := tx.Exec(`UPDATE tools SET location = ? WHERE id = ? AND location = ''`,
				seed.Location, id); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return added, nil
}
