package store

import (
	"database/sql"
	"encoding/csv"
	"io"
	"strings"
)

// WriteCSV writes the whole lending history for Excel: UTF-8 with a BOM, and
// the codes as text so that they are not shown in exponent form.
func (s *Store) WriteCSV(w io.Writer) error {
	rows, err := queryAll(s, func(r *sql.Rows) ([]string, error) {
		var name, tool, code, borrowed string
		var returned sql.NullString
		if err := r.Scan(&name, &tool, &code, &borrowed, &returned); err != nil {
			return nil, err
		}
		return []string{textCell(name), textCell(tool), `="` + code + `"`, datePart(borrowed), datePart(returned.String)}, nil
	}, `SELECT u.name, t.name, l.jan, l.borrowed_at, l.returned_at
		FROM loans l
		JOIN users u ON u.id = l.user_id
		JOIN items i ON i.jan = l.jan
		JOIN tools t ON t.id = i.tool_id
		ORDER BY l.borrowed_at, l.id`)
	if err != nil {
		return err
	}
	if _, err := io.WriteString(w, "\ufeff"); err != nil {
		return err
	}
	out := csv.NewWriter(w)
	out.UseCRLF = true
	if err := out.Write([]string{"名前", "工具名", "工具コード", "貸出日付", "返却日付"}); err != nil {
		return err
	}
	return out.WriteAll(rows)
}

// textCell stops Excel from running a typed-in value as a formula.
func textCell(v string) string {
	if v != "" && strings.ContainsRune("=+-@\t\r", rune(v[0])) {
		return "'" + v
	}
	return v
}

func datePart(stamp string) string {
	date, _, _ := strings.Cut(stamp, "T")
	return date
}
