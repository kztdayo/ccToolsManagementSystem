package label

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"io"
	"strings"
)

const pt = 72 / 25.4 // points per millimetre

// pdfPage collects the drawing commands of one page. PDF counts y upwards.
type pdfPage struct {
	bytes.Buffer
	curX, curY float64
}

func (p *pdfPage) x(mm float64) float64 { return mm * pt }
func (p *pdfPage) y(mm float64) float64 { return (pageHeight - mm) * pt }

func (p *pdfPage) rect(r rect, ox, oy float64) {
	fmt.Fprintf(p, "%.3f %.3f %.3f %.3f re f\n", p.x(ox+r.x), p.y(oy+r.y+r.h), r.w*pt, r.h*pt)
}

func (p *pdfPage) MoveTo(x, y float64) {
	p.curX, p.curY = x, y
	fmt.Fprintf(p, "%.3f %.3f m\n", p.x(x), p.y(y))
}

func (p *pdfPage) LineTo(x, y float64) {
	p.curX, p.curY = x, y
	fmt.Fprintf(p, "%.3f %.3f l\n", p.x(x), p.y(y))
}

// QuadTo writes a quadratic curve as the cubic one PDF understands.
func (p *pdfPage) QuadTo(cx, cy, x, y float64) {
	p.CubeTo(p.curX+2*(cx-p.curX)/3, p.curY+2*(cy-p.curY)/3, x+2*(cx-x)/3, y+2*(cy-y)/3, x, y)
}

func (p *pdfPage) CubeTo(ax, ay, bx, by, x, y float64) {
	p.curX, p.curY = x, y
	fmt.Fprintf(p, "%.3f %.3f %.3f %.3f %.3f %.3f c\n", p.x(ax), p.y(ay), p.x(bx), p.y(by), p.x(x), p.y(y))
}

func (p *pdfPage) Close() { p.WriteString("h\n") }

func newPage() *pdfPage {
	p := &pdfPage{}
	p.WriteString("0 g\n") // fill in black
	return p
}

// frame draws a thin grey line around r.
func (p *pdfPage) frame(r rect) {
	fmt.Fprintf(p, "0.7 G %.3f w %.3f %.3f %.3f %.3f re S\n", 0.2*pt, p.x(r.x), p.y(r.y+r.h), r.w*pt, r.h*pt)
}

// draw puts a drawing on the page with its corner at ox, oy.
func (p *pdfPage) draw(d drawing, ox, oy float64) error {
	for _, r := range d.bars {
		p.rect(r, ox, oy)
	}
	for _, t := range d.texts {
		if err := outline(t, ox, oy, p); err != nil {
			return err
		}
		p.WriteString("f\n")
	}
	return nil
}

// canvas is a page the labels are put on: of a PDF, or an SVG one to print.
type canvas interface {
	frame(r rect)
	draw(d drawing, ox, oy float64) error
}

// drawSheet puts the labels on sticker sheets, taking a page from next for each.
func drawSheet(labels []Label, sheet Sheet, next func() canvas) error {
	if len(labels) == 0 {
		return errors.New("印刷するラベルがありません")
	}
	if err := sheet.Validate(); err != nil {
		return err
	}
	perPage := sheet.Cols * sheet.Rows

	var p canvas
	for i, l := range labels {
		d, err := layout(l, sheet)
		if err != nil {
			return err
		}
		if i%perPage == 0 {
			p = next()
		}
		ox := sheet.MarginLeft + float64(i%perPage%sheet.Cols)*sheet.LabelWidth
		oy := sheet.MarginTop + float64(i%perPage/sheet.Cols)*sheet.LabelHeight
		if err := p.draw(d, ox, oy); err != nil {
			return err
		}
	}
	return nil
}

// pdfDocument writes the pages that fill draws.
func pdfDocument(w io.Writer, fill func(next func() canvas) error) error {
	var pages []*pdfPage
	err := fill(func() canvas {
		pages = append(pages, newPage())
		return pages[len(pages)-1]
	})
	if err != nil {
		return err
	}
	return writeDocument(w, pages)
}

// PDF lays the labels out on A4 sticker sheets.
func PDF(w io.Writer, labels []Label, sheet Sheet) error {
	return pdfDocument(w, func(next func() canvas) error { return drawSheet(labels, sheet, next) })
}

// writeDocument writes objects 1 (catalog), 2 (page list), then a page object
// and its content stream per page.
func writeDocument(w io.Writer, pages []*pdfPage) error {
	var out bytes.Buffer
	var offsets []int
	object := func(body string) {
		offsets = append(offsets, out.Len())
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", len(offsets), body)
	}

	out.WriteString("%PDF-1.6\n%\xe2\xe3\xcf\xd3\n")
	object("<< /Type /Catalog /Pages 2 0 R /ViewerPreferences << /PrintScaling /None >> >>")
	kids := make([]string, len(pages))
	for i := range pages {
		kids[i] = fmt.Sprintf("%d 0 R", 3+2*i)
	}
	object(fmt.Sprintf("<< /Type /Pages /Count %d /Kids [%s] >>", len(pages), strings.Join(kids, " ")))
	for i, p := range pages {
		object(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.3f %.3f] /Resources << >> /Contents %d 0 R >>",
			pageWidth*pt, pageHeight*pt, 4+2*i))
		var z bytes.Buffer
		zw := zlib.NewWriter(&z)
		if _, err := zw.Write(p.Bytes()); err != nil {
			return err
		}
		if err := zw.Close(); err != nil {
			return err
		}
		object(fmt.Sprintf("<< /Length %d /Filter /FlateDecode >>\nstream\n%s\nendstream", z.Len(), z.String()))
	}

	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(offsets)+1)
	for _, o := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets)+1, xref)
	_, err := w.Write(out.Bytes())
	return err
}
