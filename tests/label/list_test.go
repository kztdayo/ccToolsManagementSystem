package label_test

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	. "cctools/internal/label"
)

func TestListEntryWritesTheCodeAndTheNameUnderTheBarcode(t *testing.T) {
	const scale = 1.5
	l := Label{Name: "電動ドライバー", JAN: "2000000100012"}
	d, width, height, err := ListEntryForTest(l, scale)
	if err != nil {
		t.Fatal(err)
	}

	left, right, bottom := width, 0.0, 0.0
	for _, r := range d.Bars {
		left, right = min(left, r.X), max(right, r.X+r.W)
		bottom = max(bottom, r.Y+r.H)
		if r.X < 0 || r.Y < 0 || r.X+r.W > width || r.Y+r.H > height {
			t.Fatalf("bar outside its place: %+v", r)
		}
	}
	// 95 modules of 0.33 mm, enlarged.
	if want := 95 * 0.33 * scale; math.Abs(right-left-want) > 0.001 {
		t.Errorf("barcode width = %v, want %v", right-left, want)
	}

	var digits strings.Builder
	var name TextForTest
	lowestDigit := 0.0
	for _, s := range d.Texts {
		if s.S == l.Name {
			name = s
			continue
		}
		digits.WriteString(s.S)
		lowestDigit = max(lowestDigit, s.Baseline)
	}
	// The digits are not added in reading order.
	if len(digits.String()) != 13 || lowestDigit <= bottom-GuardExtraForTest*scale {
		t.Errorf("code %q is not under the bars", digits.String())
	}
	if name.S != l.Name || name.Baseline-name.Size < lowestDigit-0.001 || name.Baseline > height {
		t.Errorf("name is not under the code: %+v, code ends at %v of %v", name, lowestDigit, height)
	}
}

func TestListPDFHoldsFewerEntriesWhenTheyAreLarger(t *testing.T) {
	// entries per A4 page at each size
	for scale, perPage := range map[float64]int{0.8: 45, 1: 28, 2: 6} {
		for n, pages := range map[int]string{perPage: "/Count 1 ", perPage + 1: "/Count 2 "} {
			var buf bytes.Buffer
			if err := ListPDF(&buf, labels(n), scale); err != nil {
				t.Fatal(err)
			}
			if !bytes.Contains(buf.Bytes(), []byte(pages)) {
				t.Errorf("%v%%, %d entries: want %s", scale*100, n, pages)
			}
			if !bytes.Contains(buf.Bytes(), []byte("/PrintScaling /None")) {
				t.Error("print scaling is not disabled")
			}
			if out := os.Getenv("CCTOOLS_SAMPLE_DIR"); out != "" && n == perPage+1 && scale == 1 {
				sample := labels(n)
				sample[1] = Label{Name: "とても長い名前の工具 インパクトドライバー充電式セット", JAN: "2000000100029"}
				buf.Reset()
				if err := ListPDF(&buf, sample, scale); err != nil {
					t.Fatal(err)
				}
				os.WriteFile(filepath.Join(out, "list.pdf"), buf.Bytes(), 0o600)
			}
		}
	}
}

func TestListPDFRejectsBadInput(t *testing.T) {
	var buf bytes.Buffer
	for _, scale := range []float64{0, 0.79, 2.01} {
		if err := ListPDF(&buf, labels(1), scale); err == nil {
			t.Errorf("size %v accepted", scale)
		}
	}
	if err := ListPDF(&buf, nil, 1); err == nil {
		t.Error("an empty list accepted")
	}
	if err := ListPDF(&buf, []Label{{Name: "x", JAN: "2000000100013"}}, 1); err == nil {
		t.Error("wrong check digit accepted")
	}
}
