package xlsx_test

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"path"
	"strconv"
	"strings"
	"testing"

	. "cctools/internal/xlsx"
)

// open returns the parts of a workbook, after checking that every XML part is
// well formed and every link inside it leads somewhere.
func open(t *testing.T, data []byte) map[string]string {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	parts := map[string]string{}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		content, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		r.Close()
		parts[f.Name] = string(content)
	}
	for _, needed := range []string{"[Content_Types].xml", "_rels/.rels", "xl/workbook.xml", "xl/styles.xml"} {
		if parts[needed] == "" {
			t.Fatalf("no %s", needed)
		}
	}
	for name, content := range parts {
		if !strings.HasSuffix(name, ".xml") && !strings.HasSuffix(name, ".rels") {
			continue
		}
		d := xml.NewDecoder(strings.NewReader(content))
		for {
			token, err := d.Token()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			start, ok := token.(xml.StartElement)
			if !ok || start.Name.Local != "Relationship" {
				continue
			}
			for _, a := range start.Attr {
				if a.Name.Local != "Target" {
					continue
				}
				// Targets are relative to the folder that holds _rels.
				target := path.Join(path.Dir(path.Dir(name)), a.Value)
				if parts[target] == "" {
					t.Errorf("%s points to %s, which is not there", name, target)
				}
			}
		}
	}
	return parts
}

// cells reads the text of the first sheet by cell name.
func cells(t *testing.T, sheet string) map[string]string {
	t.Helper()
	var s struct {
		Rows []struct {
			Cells []struct {
				Ref  string `xml:"r,attr"`
				Type string `xml:"t,attr"`
				Text string `xml:"is>t"`
			} `xml:"c"`
		} `xml:"sheetData>row"`
	}
	if err := xml.Unmarshal([]byte(sheet), &s); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, row := range s.Rows {
		for _, c := range row.Cells {
			if c.Type != "inlineStr" {
				t.Errorf("%s is not stored as text", c.Ref)
			}
			got[c.Ref] = c.Text
		}
	}
	return got
}

var columns = []Column{{Title: "コード", Width: 18}, {Title: "名前", Width: 32}, {Title: "絵", Width: 22}}

func TestEachRowHasItsTextAndItsPicture(t *testing.T) {
	var buf bytes.Buffer
	err := Write(&buf, "一覧", columns, []Row{
		{Cells: []string{"2000000100012", "ドライバー <大> & 小"}, Picture: []byte("first")},
		{Cells: []string{"2000000100029", "=SUM(1)"}, Picture: []byte("second")},
	}, 30, 15)
	if err != nil {
		t.Fatal(err)
	}
	parts := open(t, buf.Bytes())

	got := cells(t, parts["xl/worksheets/sheet1.xml"])
	for ref, want := range map[string]string{
		"A1": "コード", "B1": "名前", "C1": "絵",
		"A2": "2000000100012", "B2": "ドライバー <大> & 小",
		"A3": "2000000100029", "B3": "=SUM(1)",
	} {
		if got[ref] != want {
			t.Errorf("%s = %q, want %q", ref, got[ref], want)
		}
	}
	if len(got) != 7 {
		t.Errorf("cells = %v", got)
	}

	var drawing struct {
		Anchors []struct {
			Col  int `xml:"from>col"`
			Row  int `xml:"from>row"`
			Size struct {
				CX int `xml:"cx,attr"`
				CY int `xml:"cy,attr"`
			} `xml:"ext"`
		} `xml:"oneCellAnchor"`
	}
	if err := xml.Unmarshal([]byte(parts["xl/drawings/drawing1.xml"]), &drawing); err != nil {
		t.Fatal(err)
	}
	if len(drawing.Anchors) != 2 {
		t.Fatalf("pictures = %d", len(drawing.Anchors))
	}
	for i, a := range drawing.Anchors {
		// The third column, on the row of its text; 36000 units to a millimetre.
		if a.Col != 2 || a.Row != i+1 || a.Size.CX != 30*36000 || a.Size.CY != 15*36000 {
			t.Errorf("picture %d: %+v", i, a)
		}
		name := "xl/media/image" + strconv.Itoa(i+1) + ".png"
		if parts[name] != []string{"first", "second"}[i] {
			t.Errorf("%s = %q", name, parts[name])
		}
	}
}

func TestAWorkbookWithoutRowsHasOnlyTheHeadings(t *testing.T) {
	var buf bytes.Buffer
	if err := Write(&buf, "一覧", columns, nil, 30, 15); err != nil {
		t.Fatal(err)
	}
	parts := open(t, buf.Bytes())
	if got := cells(t, parts["xl/worksheets/sheet1.xml"]); len(got) != 3 {
		t.Errorf("cells = %v", got)
	}
	if parts["xl/drawings/drawing1.xml"] != "" {
		t.Error("an empty drawing")
	}
}

// Seen in Excel: without a view of the sheet it draws the rows at four fifths
// of their height, and a long name runs under the picture unless it wraps.
func TestTheSheetLooksAsMeantInExcel(t *testing.T) {
	var buf bytes.Buffer
	if err := Write(&buf, "一覧", columns, []Row{{Cells: []string{"a", "b"}, Picture: []byte("p")}}, 30, 15); err != nil {
		t.Fatal(err)
	}
	parts := open(t, buf.Bytes())
	if !strings.Contains(parts["xl/worksheets/sheet1.xml"], `<sheetView workbookViewId="0"`) ||
		!strings.Contains(parts["xl/workbook.xml"], "<workbookView") {
		t.Error("no view of the sheet")
	}
	var styles struct {
		Formats []struct {
			Wrap string `xml:"wrapText,attr"`
		} `xml:"cellXfs>xf>alignment"`
	}
	if err := xml.Unmarshal([]byte(parts["xl/styles.xml"]), &styles); err != nil {
		t.Fatal(err)
	}
	for _, f := range styles.Formats {
		if f.Wrap != "1" {
			t.Errorf("a cell style does not wrap: %+v", styles.Formats)
		}
	}
	if len(styles.Formats) != 2 {
		t.Errorf("styles = %+v", styles.Formats)
	}
	// Printed, all the columns stay on one page across.
	for _, setting := range []string{`fitToPage="1"`, `fitToWidth="1" fitToHeight="0"`} {
		if !strings.Contains(parts["xl/worksheets/sheet1.xml"], setting) {
			t.Errorf("no %s", setting)
		}
	}
}
