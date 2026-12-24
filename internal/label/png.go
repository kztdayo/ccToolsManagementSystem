package label

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/draw"
	"image/png"
	"math"

	"golang.org/x/image/vector"
)

// 8 pixels per module keeps every bar exact (about 616 dpi).
const pxPerMM = 8 / module

type raster struct{ *vector.Rasterizer }

func px(mm float64) float32 { return float32(mm * pxPerMM) }

func (r raster) MoveTo(x, y float64) { r.Rasterizer.MoveTo(px(x), px(y)) }
func (r raster) LineTo(x, y float64) { r.Rasterizer.LineTo(px(x), px(y)) }
func (r raster) QuadTo(cx, cy, x, y float64) {
	r.Rasterizer.QuadTo(px(cx), px(cy), px(x), px(y))
}
func (r raster) CubeTo(ax, ay, bx, by, x, y float64) {
	r.Rasterizer.CubeTo(px(ax), px(ay), px(bx), px(by), px(x), px(y))
}
func (r raster) Close() { r.ClosePath() }

// PNG draws one label. The file records its resolution, so printing it at 100%
// gives the standard barcode size.
func PNG(l Label, sheet Sheet) ([]byte, error) {
	if err := sheet.Validate(); err != nil {
		return nil, err
	}
	d, err := layout(l, sheet)
	if err != nil {
		return nil, err
	}
	at := func(mm float64) int { return int(math.Round(mm * pxPerMM)) }

	img := image.NewGray(image.Rect(0, 0, at(sheet.LabelWidth), at(sheet.LabelHeight)))
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	for _, r := range d.bars {
		bar := image.Rect(at(r.x), at(r.y), at(r.x+r.w), at(r.y+r.h))
		draw.Draw(img, bar, image.Black, image.Point{}, draw.Src)
	}
	z := raster{vector.NewRasterizer(img.Bounds().Dx(), img.Bounds().Dy())}
	for _, t := range d.texts {
		if err := outline(t, 0, 0, z); err != nil {
			return nil, err
		}
	}
	z.Draw(img, img.Bounds(), image.Black, image.Point{})

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return withResolution(buf.Bytes()), nil
}

// withResolution inserts a pHYs chunk after the header chunk, which the
// standard encoder cannot write.
func withResolution(data []byte) []byte {
	const afterHeader = 8 + 25 // signature + IHDR
	perMeter := uint32(math.Round(pxPerMM * 1000))

	chunk := []byte("pHYs")
	chunk = binary.BigEndian.AppendUint32(chunk, perMeter)
	chunk = binary.BigEndian.AppendUint32(chunk, perMeter)
	chunk = append(chunk, 1) // unit: metre

	out := append([]byte{}, data[:afterHeader]...)
	out = binary.BigEndian.AppendUint32(out, uint32(len(chunk)-4))
	out = append(out, chunk...)
	out = binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(chunk))
	return append(out, data[afterHeader:]...)
}
