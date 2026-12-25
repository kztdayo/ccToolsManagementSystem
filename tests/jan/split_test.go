package jan_test

import (
	"testing"

	"cctools/internal/jan"
)

func TestSplitReadsBackWhatBuildMade(t *testing.T) {
	code, err := jan.Build(123, 45)
	if err != nil {
		t.Fatal(err)
	}
	typeNo, unitNo, ok := jan.Split(code)
	if typeNo != 123 || unitNo != 45 || !ok {
		t.Errorf("%s: %d %d %v", code, typeNo, unitNo, ok)
	}
	for _, wrong := range []string{"", "2000000100013", "4901234567894"} {
		if _, _, ok := jan.Split(wrong); ok {
			t.Errorf("%q accepted", wrong)
		}
	}
}
