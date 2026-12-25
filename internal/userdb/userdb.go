// Package userdb reads the user list of ccgateman (osuccgate.db). The database
// belongs to ccgateman, so it is only ever opened read-only.
package userdb

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"cctools/internal/jan"

	_ "modernc.org/sqlite"
)

// Person is what this system takes from ccgateman: an ID, a name and whether
// they are a student.
type Person struct {
	CardID    string `json:"-"`
	StudentNo string `json:"studentNo"`
	Name      string `json:"name"`
	Role      string `json:"-"`
}

// RoleFaculty is what ccgateman calls a teacher or other member of staff. Their
// number is not a student number.
const RoleFaculty = "教職員"

// File is the path of ccgateman's database.
type File string

// Locate chooses the database: the one set on the settings screen, else the
// environment (CCTOOLS_USER_DB, then ccgateman's own OSUCCGATE_DB_PATH).
func Locate(setting string, getenv func(string) string) File {
	for _, v := range []string{setting, getenv("CCTOOLS_USER_DB"), getenv("OSUCCGATE_DB_PATH")} {
		if v = strings.TrimSpace(v); v != "" {
			return File(filepath.Clean(v))
		}
	}
	return ""
}

// The newest registration comes first. ccgateman registers people per fiscal
// year, and a past registration is enough to borrow.
const selectPeople = `SELECT card_id, student_no, name, role_name FROM registered_users`
const newestFirst = ` ORDER BY fiscal_year DESC, updated_at DESC`

// ByCard finds the newest holder of a card. The input is what the reader typed.
func (f File) ByCard(card string) (Person, bool, error) {
	// ccgateman strips the start and end marks of a magnetic stripe.
	card = jan.Normalize(card)
	card = strings.TrimPrefix(strings.TrimPrefix(card, ";"), "%")
	card = strings.ToUpper(strings.TrimSpace(strings.TrimSuffix(card, "?")))
	p, ok, err := f.first(`UPPER(card_id) = ?`, card)
	if err != nil || !ok || p.StudentNo == "" {
		return p, ok, err
	}
	// Their latest name may be on a registration made with another card.
	return f.ByStudentNo(p.StudentNo)
}

// ByStudentNo finds the newest registration of a student number.
func (f File) ByStudentNo(no string) (Person, bool, error) {
	return f.first(`UPPER(student_no) = ?`, strings.ToUpper(jan.Normalize(no)))
}

func (f File) first(where, value string) (Person, bool, error) {
	if value == "" {
		// Still report a database that cannot be read.
		_, err := f.query(selectPeople + ` LIMIT 0`)
		return Person{}, false, err
	}
	list, err := f.query(selectPeople+` WHERE `+where+newestFirst+` LIMIT 1`, value)
	if err != nil || len(list) == 0 {
		return Person{}, false, err
	}
	return list[0], true, nil
}

// All lists everyone once, by name.
func (f File) All() ([]Person, error) {
	list, err := f.query(selectPeople + newestFirst)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	out := []Person{}
	for _, p := range list {
		key := "s:" + strings.ToUpper(p.StudentNo)
		if p.StudentNo == "" {
			key = "c:" + strings.ToUpper(p.CardID)
		}
		if !seen[key] {
			seen[key] = true
			out = append(out, p)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// open connects without any way to write.
func (f File) open() (*sql.DB, error) {
	if f == "" {
		return nil, errors.New("利用者DB（ccgateman）の場所が設定されていません。「管理」→「設定」で指定してください")
	}
	if info, err := os.Stat(string(f)); err != nil || info.IsDir() {
		return nil, fmt.Errorf("利用者DBが見つかりません: %s", f)
	}
	path := strings.NewReplacer("%", "%25", "?", "%3f", "#", "%23").Replace(filepath.ToSlash(string(f)))
	return sql.Open("sqlite", "file:"+path+"?mode=ro&_pragma=busy_timeout(3000)&_pragma=query_only(1)")
}

// query opens the database for one read only, so that ccgateman is never held up.
func (f File) query(q string, args ...any) ([]Person, error) {
	db, err := f.open()
	if err != nil {
		return nil, err
	}
	defer db.Close()
	rows, err := db.Query(q, args...)
	if err != nil {
		return nil, fmt.Errorf("利用者DBを読めません: %w", err)
	}
	defer rows.Close()
	var out []Person
	for rows.Next() {
		var p Person
		if err := rows.Scan(&p.CardID, &p.StudentNo, &p.Name, &p.Role); err != nil {
			return nil, fmt.Errorf("利用者DBを読めません: %w", err)
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("利用者DBを読めません: %w", err)
	}
	return out, nil
}
