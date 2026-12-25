package label

import (
	"fmt"
	"strings"
)

// svgPage is one A4 page as SVG, drawn in millimetres. The screen prints these;
// they hold the same shapes as the PDF, at the same places.
type svgPage struct{ strings.Builder }

func (p *svgPage) MoveTo(x, y float64) { fmt.Fprintf(p, "M%.3f %.3f", x, y) }
func (p *svgPage) LineTo(x, y float64) { fmt.Fprintf(p, "L%.3f %.3f", x, y) }

func (p *svgPage) QuadTo(cx, cy, x, y float64) {
	fmt.Fprintf(p, "Q%.3f %.3f %.3f %.3f", cx, cy, x, y)
}

func (p *svgPage) CubeTo(ax, ay, bx, by, x, y float64) {
	fmt.Fprintf(p, "C%.3f %.3f %.3f %.3f %.3f %.3f", ax, ay, bx, by, x, y)
}

func (p *svgPage) Close() { p.WriteString("Z") }

func (p *svgPage) frame(r rect) {
	fmt.Fprintf(p, `<rect x="%.3f" y="%.3f" width="%.3f" height="%.3f" fill="none" stroke="#b3b3b3" stroke-width="0.2"/>`,
		r.x, r.y, r.w, r.h)
}

// draw puts a drawing on the page with its corner at ox, oy. Text becomes
// shapes, so nothing from a tool's name is written into the page.
func (p *svgPage) draw(d drawing, ox, oy float64) error {
	for _, r := range d.bars {
		fmt.Fprintf(p, `<rect x="%.3f" y="%.3f" width="%.3f" height="%.3f"/>`, ox+r.x, oy+r.y, r.w, r.h)
	}
	for _, t := range d.texts {
		p.WriteString(`<path d="`)
		if err := outline(t, ox, oy, p); err != nil {
			return err
		}
		p.WriteString(`"/>`)
	}
	return nil
}

// svgPages collects the pages that fill draws.
func svgPages(fill func(next func() canvas) error) ([]string, error) {
	var pages []*svgPage
	err := fill(func() canvas {
		pages = append(pages, &svgPage{})
		return pages[len(pages)-1]
	})
	if err != nil {
		return nil, err
	}
	out := make([]string, len(pages))
	for i, p := range pages {
		out[i] = fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="%vmm" height="%vmm" viewBox="0 0 %v %v">%s</svg>`,
			pageWidth, pageHeight, pageWidth, pageHeight, p.String())
	}
	return out, nil
}

// SVG lays the labels out on A4 sticker sheets as PDF does, one SVG per page.
func SVG(labels []Label, sheet Sheet) ([]string, error) {
	return svgPages(func(next func() canvas) error { return drawSheet(labels, sheet, next) })
}

// ListSVG lays the tools out as ListPDF does, one SVG per page.
func ListSVG(labels []Label, scale float64) ([]string, error) {
	return svgPages(func(next func() canvas) error { return drawList(labels, scale, next) })
}
