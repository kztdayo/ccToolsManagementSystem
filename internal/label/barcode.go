package label

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
)

// The picture of a barcode alone, for a spreadsheet: the printed symbol without
// its digits. Lengths are in modules.
const (
	pictureMargin = 3 // above and below the bars
	pictureBars   = 54
	pictureRows   = pictureMargin + pictureBars + guardExtra/module + pictureMargin
	picturePixels = 4 // for one module
)

// The size at which to show the picture, in millimetres.
const (
	BarcodeWidth  = symbolWidth
	BarcodeHeight = pictureRows * module
)

// BarcodePNG draws the bars of a code as a black and white picture.
func BarcodePNG(number string) ([]byte, error) {
	d, err := symbol(number, 11*module, pictureMargin*module, pictureBars*module)
	if err != nil {
		return nil, err
	}
	pixel := func(mm float64) int { return int(math.Round(mm / module * picturePixels)) }
	img := image.NewPaletted(image.Rect(0, 0, pixel(BarcodeWidth), pixel(BarcodeHeight)),
		color.Palette{color.White, color.Black})
	for _, bar := range d.bars {
		for y := pixel(bar.y); y < pixel(bar.y+bar.h); y++ {
			for x := pixel(bar.x); x < pixel(bar.x+bar.w); x++ {
				img.SetColorIndex(x, y, 1)
			}
		}
	}
	var buf bytes.Buffer
	err = png.Encode(&buf, img)
	return buf.Bytes(), err
}
