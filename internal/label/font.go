package label

import (
	"errors"
	"os"
	"path/filepath"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// Japanese fonts that come with Windows, in order of preference.
var fontFiles = []string{"BIZ-UDGothicR.ttc", "YuGothM.ttc", "meiryo.ttc", "msgothic.ttc"}

var loadFont = sync.OnceValues(func() (*sfnt.Font, error) {
	windows := os.Getenv("WINDIR")
	if windows == "" {
		windows = `C:\Windows`
	}
	for _, name := range fontFiles {
		data, err := os.ReadFile(filepath.Join(windows, "Fonts", name))
		if err != nil {
			continue
		}
		collection, err := sfnt.ParseCollection(data)
		if err != nil {
			continue
		}
		return collection.Font(0)
	}
	return nil, errors.New("日本語フォントが見つかりません")
})

// pathSink receives glyph outlines in millimetres.
type pathSink interface {
	MoveTo(x, y float64)
	LineTo(x, y float64)
	QuadTo(cx, cy, x, y float64)
	CubeTo(ax, ay, bx, by, x, y float64)
	Close()
}

const unitsPerEm = 1000 // resolution the outlines are loaded at

// outline traces a centred line of text, shrunk if it exceeds its width.
// Text becomes plain shapes, so the PDF needs no embedded font.
func outline(t text, offsetX, offsetY float64, out pathSink) error {
	f, err := loadFont()
	if err != nil {
		return err
	}
	var buf sfnt.Buffer
	ppem := fixed.I(unitsPerEm)

	var glyphs []sfnt.GlyphIndex
	var advances []float64
	total := 0.0
	for _, r := range t.s {
		g, err := f.GlyphIndex(&buf, r)
		if err != nil {
			return err
		}
		a, err := f.GlyphAdvance(&buf, g, ppem, font.HintingNone)
		if err != nil {
			return err
		}
		glyphs = append(glyphs, g)
		advances = append(advances, float64(a)/64)
		total += float64(a) / 64
	}

	scale := t.size / unitsPerEm
	if t.maxWidth > 0 && total*scale > t.maxWidth {
		scale = t.maxWidth / total
	}
	pen := offsetX + t.centerX - total*scale/2
	baseline := offsetY + t.baseline
	for i, g := range glyphs {
		segments, err := f.LoadGlyph(&buf, g, ppem, nil)
		if err != nil {
			return err
		}
		x := func(p fixed.Point26_6) float64 { return pen + float64(p.X)/64*scale }
		y := func(p fixed.Point26_6) float64 { return baseline + float64(p.Y)/64*scale }
		open := false
		for _, s := range segments {
			a, b, c := s.Args[0], s.Args[1], s.Args[2]
			switch s.Op {
			case sfnt.SegmentOpMoveTo:
				if open {
					out.Close()
				}
				out.MoveTo(x(a), y(a))
				open = true
			case sfnt.SegmentOpLineTo:
				out.LineTo(x(a), y(a))
			case sfnt.SegmentOpQuadTo:
				out.QuadTo(x(a), y(a), x(b), y(b))
			case sfnt.SegmentOpCubeTo:
				out.CubeTo(x(a), y(a), x(b), y(b), x(c), y(c))
			}
		}
		if open {
			out.Close()
		}
		pen += advances[i] * scale
	}
	return nil
}
