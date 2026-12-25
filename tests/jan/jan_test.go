package jan_test

import (
	"testing"

	. "cctools/internal/jan"
)

// The two codes are the examples written in the planning document.
func TestBuildMatchesPlanExamples(t *testing.T) {
	for unit, want := range map[int]string{1: "2000000100012", 2: "2000000100029"} {
		got, err := Build(1, unit)
		if err != nil || got != want {
			t.Fatalf("Build(1,%d) = %q, %v; want %q", unit, got, err, want)
		}
	}
}

func TestBuildRejectsNumbersThatDoNotFit(t *testing.T) {
	for _, c := range [][2]int{{0, 1}, {1, 0}, {1000000, 1}, {1, 10000}} {
		if _, err := Build(c[0], c[1]); err == nil {
			t.Errorf("Build(%d,%d) succeeded, want error", c[0], c[1])
		}
	}
}

func TestIsToolCode(t *testing.T) {
	for code, want := range map[string]bool{
		"2000000100012": true,
		"2000000100013": false, // wrong check digit
		"4901234567894": false, // commercial product
		"200000010001":  false,
		"20000001000a2": false,
		"":              false,
	} {
		if got := IsToolCode(code); got != want {
			t.Errorf("IsToolCode(%q) = %v, want %v", code, got, want)
		}
	}
}

func TestNormalizeFullWidthInput(t *testing.T) {
	if got := Normalize(" ２００００００１０００１２　\r\n"); got != "2000000100012" {
		t.Fatalf("got %q", got)
	}
	if got := Normalize("；ＡＢ－１２？"); got != ";AB-12?" {
		t.Fatalf("got %q", got)
	}
}
