package label_test

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	. "cctools/internal/label"
)

func labels(n int) []Label {
	out := make([]Label, n)
	for i := range out {
		out[i] = Label{Name: "電動ドライバー", JAN: "2000000100012"}
	}
	return out
}

func TestPDFFillsOnePagePerSheet(t *testing.T) {
	for n, pages := range map[int]string{1: "/Count 1", 24: "/Count 1", 25: "/Count 2"} {
		var buf bytes.Buffer
		if err := PDF(&buf, labels(n), DefaultSheet()); err != nil {
			t.Fatal(err)
		}
		if !bytes.HasPrefix(buf.Bytes(), []byte("%PDF-")) || !bytes.Contains(buf.Bytes(), []byte(pages)) {
			t.Errorf("%d labels: want %s", n, pages)
		}
		// Printing must default to 100%.
		if !bytes.Contains(buf.Bytes(), []byte("/PrintScaling /None")) {
			t.Error("print scaling is not disabled")
		}
		if out := os.Getenv("CCTOOLS_SAMPLE_DIR"); out != "" && n == 25 {
			os.WriteFile(filepath.Join(out, "labels.pdf"), buf.Bytes(), 0o600)
		}
	}
}

// What the PDF and the printed page both draw.
func TestBarsAreAtStandardSize(t *testing.T) {
	sheet := DefaultSheet()
	d, err := LayoutForTest(labels(1)[0], sheet)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Bars) != 30 {
		t.Fatalf("bars = %d, want 30", len(d.Bars))
	}
	// The start guard is bar, space, bar, each exactly one module wide.
	first, second, last := d.Bars[0], d.Bars[1], d.Bars[29]
	if math.Abs(first.W-0.33) > 1e-9 || math.Abs(second.X-first.X-0.66) > 1e-9 {
		t.Errorf("start guard = %+v %+v", first, second)
	}
	// Left and right quiet zones are kept.
	if first.X < 11*0.33 || sheet.LabelWidth-(last.X+last.W) < 7*0.33 {
		t.Errorf("quiet zone too small: %+v %+v", first, last)
	}
}

func TestRejectsBadInput(t *testing.T) {
	var buf bytes.Buffer
	if err := PDF(&buf, nil, DefaultSheet()); err == nil {
		t.Error("no labels accepted")
	}
	if err := PDF(&buf, []Label{{Name: "x", JAN: "2000000100013"}}, DefaultSheet()); err == nil {
		t.Error("wrong check digit accepted")
	}
	narrow, wide := DefaultSheet(), DefaultSheet()
	narrow.LabelWidth = 30
	wide.Cols = 4
	for _, s := range []Sheet{narrow, wide, {}} {
		if s.Validate() == nil {
			t.Errorf("accepted %+v", s)
		}
	}
}
