// The tests are in tests/label, outside this package. These show them what is
// drawn; the program itself does not use them.

package label

const GuardExtraForTest = guardExtra

type BarForTest struct{ X, Y, W, H float64 }

type TextForTest struct {
	S              string
	Baseline, Size float64
}

type DrawingForTest struct {
	Bars  []BarForTest
	Texts []TextForTest
}

func forTest(d drawing) DrawingForTest {
	var out DrawingForTest
	for _, r := range d.bars {
		out.Bars = append(out.Bars, BarForTest{r.x, r.y, r.w, r.h})
	}
	for _, t := range d.texts {
		out.Texts = append(out.Texts, TextForTest{t.s, t.baseline, t.size})
	}
	return out
}

func LayoutForTest(l Label, s Sheet) (DrawingForTest, error) {
	d, err := layout(l, s)
	return forTest(d), err
}

func ListEntryForTest(l Label, scale float64) (DrawingForTest, float64, float64, error) {
	d, width, height, err := listEntry(l, scale)
	return forTest(d), width, height, err
}
