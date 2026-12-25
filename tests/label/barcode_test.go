package label_test

import (
	"bytes"
	"image/png"
	"math"
	"testing"

	"github.com/boombuler/barcode/ean"

	. "cctools/internal/label"
)

// The picture that goes into a spreadsheet: the bars as JAN defines them, with
// the quiet zones a scanner needs, in the same proportions as the printed label.
func TestBarcodePNG(t *testing.T) {
	const number, px = "2000000100012", 4
	if math.Abs(BarcodeWidth-37.29) > 1e-9 {
		t.Errorf("%v mm wide, want the standard 37.29", BarcodeWidth)
	}
	data, err := BarcodePNG(number)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	width, height := img.Bounds().Dx(), img.Bounds().Dy()
	if width != 113*px || float64(height)/float64(width) != BarcodeHeight/BarcodeWidth {
		t.Fatalf("%d × %d pixels for %v × %v mm", width, height, BarcodeWidth, BarcodeHeight)
	}

	code, err := ean.Encode(number)
	if err != nil {
		t.Fatal(err)
	}
	dark := func(x, y int) bool {
		r, _, _, _ := img.At(x, y).RGBA()
		return r < 0x8000
	}
	for x := range width {
		want := false
		if i := x/px - 11; i >= 0 && i < 95 {
			r, _, _, _ := code.At(i, 0).RGBA()
			want = r == 0
		}
		if dark(x, height/2) != want {
			t.Fatalf("pixel %d: dark = %v", x, !want)
		}
	}
	// A border all round, and the guard bars reach below the others.
	low := height - 4*px
	for x := range width {
		if dark(x, 0) || dark(x, height-1) {
			t.Fatalf("bar touches the edge at %d", x)
		}
	}
	if !dark(11*px, low) {
		t.Error("the start guard is not longer")
	}
	for x := (11 + 3) * px; x < (11+45)*px; x++ {
		if dark(x, low) {
			t.Fatalf("a data bar reaches as low as the guards at %d", x)
		}
	}

	if _, err := BarcodePNG("2000000100013"); err == nil {
		t.Error("wrong check digit accepted")
	}
}
