package store

import (
	"database/sql"
	"errors"
	"slices"
	"strings"

	"cctools/internal/jan"
)

// Item states.
const (
	StatusStock  = "stock"
	StatusLoaned = "loaned"
	StatusLost   = "lost"
	StatusRepair = "repair"
)

const maxPerAdd = 200

// Item is one physical tool.
type Item struct {
	JAN         string `json:"jan"`
	ToolID      int64  `json:"toolId"`
	Name        string `json:"name"`
	Location    string `json:"location"`
	HasCode     bool   `json:"hasCode"`
	Status      string `json:"status"`
	OverdueDays int    `json:"overdueDays"`
	OpenLoan    bool   `json:"openLoan"` // someone still has it
	Photo       string `json:"photo"`    // address of the picture, set by the app
	Tag         string `json:"tag"`      // lending class of its tool
	Notice      string `json:"notice"`   // what the borrower is told first
}

// Tool is a kind of tool with its unit counts.
type Tool struct {
	ID        int64   `json:"id"`
	Name      string  `json:"name"`
	Location  string  `json:"location"`
	Photo     string  `json:"photo"`
	HasCode   bool    `json:"hasCode"`
	Total     int     `json:"total"`
	Available int     `json:"available"`
	Details   Details `json:"details"`
}

// CodelessTool is a tool that carries no label, with its open loans.
type CodelessTool struct {
	Tool  Tool   `json:"tool"`
	Loans []Loan `json:"loans"`
}

// PublicTool is the only information shown on the web page.
type PublicTool struct {
	Name      string `json:"name"`
	Available int    `json:"available"`
	Total     int    `json:"total"`
	NoLoan    bool   `json:"noLoan,omitempty"` // it stays in the center
}

// AddTool registers count units. Units of an existing name continue its numbering.
func (s *Store) AddTool(name string, count int, hasCode bool) ([]string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, errors.New("工具名を入力してください")
	}
	if count < 1 || count > maxPerAdd {
		return nil, errors.New("個数は1〜200で入力してください")
	}
	var codes []string
	err := s.inTx(func(tx *sql.Tx) (err error) {
		codes, err = addUnits(tx, name, count, hasCode)
		return
	})
	if err != nil {
		return nil, err
	}
	return codes, nil
}

func addUnits(tx *sql.Tx, name string, count int, hasCode bool) ([]string, error) {
	var id int64
	var had bool
	err := tx.QueryRow(`SELECT id, has_code FROM tools WHERE name = ?`, name).Scan(&id, &had)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		res, err := tx.Exec(`INSERT INTO tools (name, has_code) VALUES (?, ?)`, name, hasCode)
		if err != nil {
			return nil, err
		}
		if id, err = res.LastInsertId(); err != nil {
			return nil, err
		}
	case err != nil:
		return nil, err
	case had != hasCode:
		var units int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM live_items WHERE tool_id = ?`, id).Scan(&units); err != nil {
			return nil, err
		}
		if units > 0 {
			return nil, errors.New("同じ名前の工具が、コードの有無が違う形で登録されています。別の名前にしてください")
		}
		if _, err := tx.Exec(`UPDATE tools SET has_code = ? WHERE id = ?`, hasCode, id); err != nil {
			return nil, err
		}
	}

	var last int
	if err := tx.QueryRow(`SELECT COALESCE(MAX(unit_no), 0) FROM items WHERE tool_id = ?`, id).Scan(&last); err != nil {
		return nil, err
	}
	var codes []string
	for unit := last + 1; unit <= last+count; unit++ {
		code, err := jan.Build(int(id), unit)
		if err != nil {
			return nil, err
		}
		if _, err := tx.Exec(`INSERT INTO items (jan, tool_id, unit_no, status) VALUES (?, ?, ?, ?)`,
			code, id, unit, StatusStock); err != nil {
			return nil, err
		}
		codes = append(codes, code)
	}
	return codes, nil
}

// SetToolLocation records where a tool is kept.
func (s *Store) SetToolLocation(toolID int64, location string) error {
	_, err := s.db.Exec(`UPDATE tools SET location = ? WHERE id = ?`, strings.TrimSpace(location), toolID)
	return err
}

// Tools lists every tool kind that has units.
func (s *Store) Tools() ([]Tool, error) {
	return queryAll(s, func(r *sql.Rows) (t Tool, err error) {
		d := &t.Details
		err = r.Scan(&t.ID, &t.Name, &t.Location, &t.HasCode, &t.Total, &t.Available,
			&d.Code, &d.RegNo, &d.Model, &d.Category, &d.Shelf, &d.Tier, &d.Tag,
			&d.Description, &d.Aliases, &d.Note)
		return
	}, `SELECT t.id, t.name, t.location, t.has_code,
			COUNT(i.jan), COALESCE(SUM(i.status = 'stock'), 0),
			COALESCE(d.code, ''), COALESCE(d.reg_no, ''), COALESCE(d.model, ''),
			COALESCE(d.category, ''), COALESCE(d.shelf, ''), COALESCE(d.tier, 0),
			COALESCE(d.tag, ''), COALESCE(d.description, ''), COALESCE(d.aliases, ''),
			COALESCE(d.note, '')
		FROM tools t
		JOIN live_items i ON i.tool_id = t.id
		LEFT JOIN tool_details d ON d.tool_id = t.id
		GROUP BY t.id ORDER BY t.name`)
}

func (s *Store) items(where string, args ...any) ([]Item, error) {
	isOff, err := s.offDays()
	if err != nil {
		return nil, err
	}
	now := s.Now()
	return queryAll(s, func(r *sql.Rows) (Item, error) {
		var it Item
		var borrowed sql.NullString
		var note string
		if err := r.Scan(&it.JAN, &it.ToolID, &it.Name, &it.Location, &it.HasCode, &it.Status, &borrowed,
			&it.Tag, &note); err != nil {
			return it, err
		}
		it.Notice = notice(it.Tag, note)
		it.OpenLoan = borrowed.Valid
		if it.Status == StatusLoaned && borrowed.Valid {
			t, err := parseStamp(borrowed.String)
			if err != nil {
				return it, err
			}
			it.OverdueDays = overdueDays(t, now, isOff)
		}
		return it, nil
	}, `SELECT i.jan, i.tool_id, t.name, t.location, t.has_code, i.status, l.borrowed_at,
			COALESCE(d.tag, ''), COALESCE(d.note, '')
		FROM live_items i
		JOIN tools t ON t.id = i.tool_id
		LEFT JOIN tool_details d ON d.tool_id = t.id
		LEFT JOIN loans l ON l.jan = i.jan AND l.returned_at IS NULL
		`+where+` ORDER BY i.jan`, args...)
}

// Items lists every unit.
func (s *Store) Items() ([]Item, error) { return s.items("") }

// Item looks one unit up by its code.
func (s *Store) Item(code string) (Item, bool, error) {
	list, err := s.items(`WHERE i.jan = ?`, code)
	if err != nil || len(list) == 0 {
		return Item{}, false, err
	}
	return list[0], true, nil
}

// PickStock chooses an available unit of a tool that is not in exclude.
func (s *Store) PickStock(toolID int64, exclude []string) (Item, error) {
	list, err := s.items(`WHERE i.tool_id = ? AND i.status = 'stock'`, toolID)
	if err != nil {
		return Item{}, err
	}
	for _, it := range list {
		if it.Tag != TagNoLoan && !slices.Contains(exclude, it.JAN) {
			return it, nil
		}
	}
	return Item{}, errors.New("貸し出せる在庫がありません")
}

// SetItemStatus marks a unit as lost, under repair, or back in stock.
func (s *Store) SetItemStatus(code, status string) error {
	if !slices.Contains([]string{StatusStock, StatusLost, StatusRepair}, status) {
		return errors.New("その状態には変更できません")
	}
	return s.inTx(func(tx *sql.Tx) error {
		var open int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM loans WHERE jan = ? AND returned_at IS NULL`, code).Scan(&open); err != nil {
			return err
		}
		// A lost item keeps its loan open so that it stays on the daily check.
		if open > 0 && status != StatusLost {
			return errors.New("貸出中です。先に返却してください")
		}
		res, err := tx.Exec(`UPDATE items SET status = ? WHERE jan IN (SELECT jan FROM live_items WHERE jan = ?)`,
			status, code)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return errors.New("登録されていない工具コードです")
		}
		return nil
	})
}

// DeleteUnits takes units off the lists, all of them or none. What was lent
// stays in the history. A unit that has not come back cannot be deleted.
func (s *Store) DeleteUnits(codes []string) error {
	if len(codes) == 0 {
		return errors.New("工具が選ばれていません")
	}
	now := stamp(s.Now())
	return s.inTx(func(tx *sql.Tx) error {
		for _, code := range codes {
			var open int
			if err := tx.QueryRow(`SELECT COUNT(*) FROM loans WHERE jan = ? AND returned_at IS NULL`, code).Scan(&open); err != nil {
				return err
			}
			if open > 0 {
				return errors.New("返却されていないため削除できません。先に「手動で返却」してください: " + code)
			}
			res, err := tx.Exec(`INSERT INTO deleted_items (jan, deleted_at)
				SELECT jan, ? FROM live_items WHERE jan = ?`, now, code)
			if err != nil {
				return err
			}
			if n, err := res.RowsAffected(); err != nil || n == 0 {
				return errors.New("登録されていない工具コードです: " + code)
			}
		}
		return nil
	})
}

// CodelessTools lists the tools without a label and who has them.
func (s *Store) CodelessTools() ([]CodelessTool, error) {
	tools, err := s.Tools()
	if err != nil {
		return nil, err
	}
	loans, err := s.OpenLoans()
	if err != nil {
		return nil, err
	}
	out := []CodelessTool{}
	for _, t := range tools {
		if t.HasCode {
			continue
		}
		c := CodelessTool{Tool: t, Loans: []Loan{}}
		for _, l := range loans {
			if l.ToolID == t.ID {
				c.Loans = append(c.Loans, l)
			}
		}
		// What stays in the center is listed only while some of it is still out.
		if t.Details.Tag == TagNoLoan {
			if len(c.Loans) == 0 {
				continue
			}
			c.Tool.Available = 0
		}
		out = append(out, c)
	}
	return out, nil
}

// PublicStatus returns the counts shown on the web page. It holds no names of
// people and no check results.
func (s *Store) PublicStatus() ([]PublicTool, error) {
	return queryAll(s, func(r *sql.Rows) (p PublicTool, err error) {
		err = r.Scan(&p.Name, &p.Available, &p.Total, &p.NoLoan)
		if p.NoLoan {
			p.Available = 0
		}
		return
	}, `SELECT t.name, SUM(i.status = 'stock'), COUNT(*), COALESCE(d.tag, '') = ?
		FROM live_items i JOIN tools t ON t.id = i.tool_id
		LEFT JOIN tool_details d ON d.tool_id = t.id
		GROUP BY t.id ORDER BY t.name`, TagNoLoan)
}
