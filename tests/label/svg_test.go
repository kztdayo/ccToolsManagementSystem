package label_test

import (
	"encoding/xml"
	"fmt"
	"io"
	"strings"
	"testing"

	. "cctools/internal/label"
)

// parse reads a page as XML and counts its elements by name.
func parse(t *testing.T, page string) map[string]int {
	t.Helper()
	count := map[string]int{}
	d := xml.NewDecoder(strings.NewReader(page))
	for {
		tok, err := d.Token()
		if err == io.EOF {
			return count
		}
		if err != nil {
			t.Fatal(err)
		}
		if e, ok := tok.(xml.StartElement); ok {
			count[e.Name.Local]++
		}
	}
}

func TestTheScreenPrintsTheSamePagesAsThePDF(t *testing.T) {
	for what, c := range map[string]struct {
		perPage int
		draw    func([]Label) ([]string, error)
	}{
		"sticker sheet": {24, func(l []Label) ([]string, error) { return SVG(l, DefaultSheet()) }},
		"list at 100%":  {28, func(l []Label) ([]string, error) { return ListSVG(l, 1) }},
		"list at 200%":  {6, func(l []Label) ([]string, error) { return ListSVG(l, 2) }},
	} {
		for n, want := range map[int]int{c.perPage: 1, c.perPage + 1: 2} {
			pages, err := c.draw(labels(n))
			if err != nil {
				t.Fatal(err)
			}
			if len(pages) != want {
				t.Errorf("%s, %d labels: %d pages, want %d", what, n, len(pages), want)
				continue
			}
			for _, page := range pages {
				if !strings.HasPrefix(page, `<svg xmlns="http://www.w3.org/2000/svg" width="210mm" height="297mm" viewBox="0 0 210 297">`) {
					t.Errorf("%s: not an A4 page in millimetres: %.120s", what, page)
				}
				// Letters are shapes, as in the PDF, so no font is needed.
				if parse(t, page)["text"] != 0 {
					t.Errorf("%s: a page holds text", what)
				}
			}
		}
	}
}

func TestSVGPutsEveryBarWhereThePDFDoes(t *testing.T) {
	l := Label{Name: "ペンチ", JAN: "2000000100012"}
	sheet := DefaultSheet()
	d, err := LayoutForTest(l, sheet)
	if err != nil {
		t.Fatal(err)
	}
	pages, err := SVG([]Label{l}, sheet)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range d.Bars {
		want := fmt.Sprintf(`<rect x="%.3f" y="%.3f" width="%.3f" height="%.3f"/>`,
			sheet.MarginLeft+r.X, sheet.MarginTop+r.Y, r.W, r.H)
		if !strings.Contains(pages[0], want) {
			t.Fatalf("missing %s", want)
		}
	}
	// One path per digit and one for the name.
	if got := parse(t, pages[0]); got["rect"] != len(d.Bars) || got["path"] != len(d.Texts) {
		t.Errorf("%d bars and %d texts, got %v", len(d.Bars), len(d.Texts), got)
	}
}

func TestSVGRejectsWhatThePDFRejects(t *testing.T) {
	wrong := []Label{{Name: "x", JAN: "2000000100013"}} // wrong check digit
	for what, draw := range map[string]func() ([]string, error){
		"empty sheet": func() ([]string, error) { return SVG(nil, DefaultSheet()) },
		"empty list":  func() ([]string, error) { return ListSVG(nil, 1) },
		"bad sheet":   func() ([]string, error) { return SVG(labels(1), Sheet{}) },
		"bad size":    func() ([]string, error) { return ListSVG(labels(1), 0.79) },
		"bad code":    func() ([]string, error) { return SVG(wrong, DefaultSheet()) },
		"bad in list": func() ([]string, error) { return ListSVG(wrong, 1) },
	} {
		if pages, err := draw(); err == nil || pages != nil {
			t.Errorf("%s accepted", what)
		}
	}
}
