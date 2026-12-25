package store

import (
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"cctools/internal/jan"
)

// Restored is a tool to register with the codes it had.
type Restored struct {
	Seed
	HasCode bool
	Codes   []string
}

// RestoreTools registers tools with the codes they had, so that the labels on
// their units still work. A tool whose name is registered is left as it is. One
// whose number another tool has is not registered, and is named in taken.
func (s *Store) RestoreTools(tools []Restored) (added int, taken []string, err error) {
	err = s.inTx(func(tx *sql.Tx) error {
		for _, t := range tools {
			var found int
			if err := tx.QueryRow(`SELECT COUNT(*) FROM tools WHERE name = ?`, t.Name).Scan(&found); err != nil {
				return err
			}
			if found > 0 {
				continue
			}
			typeNo, units, err := numbers(t.Codes)
			if err != nil {
				return fmt.Errorf("%s: %w", t.Name, err)
			}
			if err := tx.QueryRow(`SELECT COUNT(*) FROM tools WHERE id = ?`, typeNo).Scan(&found); err != nil {
				return err
			}
			if found > 0 {
				taken = append(taken, t.Name)
				continue
			}
			if _, err := tx.Exec(`INSERT INTO tools (id, name, location, has_code) VALUES (?, ?, ?, ?)`,
				typeNo, t.Name, t.Location, t.HasCode); err != nil {
				return err
			}
			for i, code := range t.Codes {
				if _, err := tx.Exec(`INSERT INTO items (jan, tool_id, unit_no, status) VALUES (?, ?, ?, ?)`,
					code, typeNo, units[i], StatusStock); err != nil {
					return err
				}
			}
			if err := setDetails(tx, int64(typeNo), t.Details); err != nil {
				return err
			}
			added++
		}
		return nil
	})
	if err != nil {
		return 0, nil, err
	}
	return added, taken, nil
}

// numbers reads the tool number and the unit numbers out of the codes of one tool.
func numbers(codes []string) (typeNo int, units []int, err error) {
	for _, code := range codes {
		t, u, ok := jan.Split(code)
		if !ok || (typeNo != 0 && t != typeNo) || slices.Contains(units, u) {
			return 0, nil, errors.New("工具コードが正しくありません: " + code)
		}
		typeNo, units = t, append(units, u)
	}
	if typeNo == 0 {
		return 0, nil, errors.New("工具コードがありません")
	}
	return typeNo, units, nil
}

// ReserveTypes keeps new tools from being given a number up to n: those numbers
// are on the labels of tools that are yet to be restored.
func (s *Store) ReserveTypes(n int) error {
	return s.inTx(func(tx *sql.Tx) error {
		res, err := tx.Exec(`UPDATE sqlite_sequence SET seq = MAX(seq, ?) WHERE name = 'tools'`, n)
		if err != nil {
			return err
		}
		if changed, err := res.RowsAffected(); err != nil || changed > 0 {
			return err
		}
		_, err = tx.Exec(`INSERT INTO sqlite_sequence (name, seq) VALUES ('tools', ?)`, n)
		return err
	})
}

// Registered has the name of every tool ever registered, true while it has units.
func (s *Store) Registered() (map[string]bool, error) {
	type tool struct {
		name string
		live bool
	}
	tools, err := queryAll(s, func(r *sql.Rows) (t tool, err error) {
		err = r.Scan(&t.name, &t.live)
		return
	}, `SELECT t.name, EXISTS (SELECT 1 FROM live_items i WHERE i.tool_id = t.id) FROM tools t`)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, t := range tools {
		out[t.name] = t.live
	}
	return out, nil
}
