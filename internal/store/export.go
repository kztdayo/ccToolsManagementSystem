package store

import (
	"database/sql"
	"encoding/csv"
	"errors"
	"io"
	"slices"
	"strings"

	"cctools/internal/label"
	"cctools/internal/xlsx"
)

// WriteCSV writes the whole lending history.
func (s *Store) WriteCSV(w io.Writer) error {
	rows, err := queryAll(s, func(r *sql.Rows) ([]string, error) {
		var name, tool, code, borrowed string
		var returned sql.NullString
		if err := r.Scan(&name, &tool, &code, &borrowed, &returned); err != nil {
			return nil, err
		}
		return []string{textCell(name), textCell(tool), codeCell(code), datePart(borrowed), datePart(returned.String)}, nil
	}, `SELECT u.name, t.name, l.jan, l.borrowed_at, l.returned_at
		FROM loans l
		JOIN users u ON u.id = l.user_id
		JOIN items i ON i.jan = l.jan
		JOIN tools t ON t.id = i.tool_id
		ORDER BY l.borrowed_at, l.id`)
	if err != nil {
		return err
	}
	return writeExcelCSV(w, []string{"名前", "工具名", "工具コード", "貸出日付", "返却日付"}, rows)
}

// labelledUnit is a unit that carries a label, with where its tool is kept.
type labelledUnit struct {
	label.Label
	Location string
}

// labelled returns each unit that carries a label, in the order of the codes.
func (s *Store) labelled() ([]labelledUnit, error) {
	return queryAll(s, func(r *sql.Rows) (u labelledUnit, err error) {
		err = r.Scan(&u.JAN, &u.Name, &u.Location)
		return
	}, `SELECT i.jan, t.name, t.location
		FROM live_items i
		JOIN tools t ON t.id = i.tool_id
		WHERE t.has_code = 1
		ORDER BY i.jan`)
}

// WriteCodeCSV writes the code and the name of each unit that carries a label.
func (s *Store) WriteCodeCSV(w io.Writer) error {
	units, err := s.labelled()
	if err != nil {
		return err
	}
	rows := make([][]string, len(units))
	for i, u := range units {
		rows[i] = []string{codeCell(u.JAN), textCell(u.Name)}
	}
	return writeExcelCSV(w, []string{"工具コード", "工具名"}, rows)
}

// WriteCodeExcel writes the labelled units as data for TEPRA's software (SPC10),
// whose equipment label takes the name, the kind of asset, the number and the
// barcode from the first four columns. It draws the barcode itself from the
// digits: for JAN-13 it takes twelve and adds the check digit. The picture after
// them is only to look at.
func (s *Store) WriteCodeExcel(w io.Writer) error {
	units, err := s.labelled()
	if err != nil {
		return err
	}
	return writeTepra(w, units)
}

// WriteCodeExcelOf is WriteCodeExcel for the chosen units only. It writes
// nothing if one of them has no label.
func (s *Store) WriteCodeExcelOf(w io.Writer, codes []string) error {
	if len(codes) == 0 {
		return errors.New("出力する工具を選んでください")
	}
	all, err := s.labelled()
	if err != nil {
		return err
	}
	found := map[string]bool{}
	var units []labelledUnit
	for _, u := range all {
		if slices.Contains(codes, u.JAN) {
			units, found[u.JAN] = append(units, u), true
		}
	}
	for _, code := range codes {
		if !found[code] {
			return errors.New("ラベルを作れない工具です: " + code)
		}
	}
	return writeTepra(w, units)
}

func writeTepra(w io.Writer, units []labelledUnit) error {
	rows := make([]xlsx.Row, len(units))
	for i, u := range units {
		picture, err := label.BarcodePNG(u.JAN)
		if err != nil {
			return err
		}
		rows[i] = xlsx.Row{Cells: []string{u.Name, u.Location, u.JAN, u.JAN[:12]}, Picture: picture}
	}
	columns := []xlsx.Column{
		{Title: "備品名", Width: 32}, {Title: "資産種別", Width: 14}, {Title: "管理番号", Width: 18},
		{Title: "バーコード", Width: 18}, {Title: "見本", Width: 22},
	}
	return xlsx.Write(w, "工具コード", columns, rows, label.BarcodeWidth, label.BarcodeHeight)
}

// writeExcelCSV writes a table that Excel opens as it is: UTF-8 with a BOM.
func writeExcelCSV(w io.Writer, header []string, rows [][]string) error {
	if _, err := io.WriteString(w, "\ufeff"); err != nil {
		return err
	}
	out := csv.NewWriter(w)
	out.UseCRLF = true
	if err := out.Write(header); err != nil {
		return err
	}
	return out.WriteAll(rows)
}

// codeCell keeps a code as text, so that Excel does not show it in exponent form.
func codeCell(code string) string { return `="` + code + `"` }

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
