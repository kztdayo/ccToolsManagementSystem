package label

import (
	"errors"
	"io"
)

// The list has one framed entry per tool. Sizes are in mm at 100%.
const (
	listPad    = 2.0 // inside the frame
	listWidth  = symbolWidth + 2*listPad
	listHeight = listPad + barHeight + belowBars + nameRoom + listPad

	listGap    = 2.0  // between entries, at every size
	listMargin = 10.0 // of the page, which printers cannot fill

	minScale, maxScale = 0.8, 2.0 // the sizes the JAN standard allows
)

// listEntry draws one tool of the list: the barcode with its code, and the name
// under them. It returns the size of the entry.
func listEntry(l Label, scale float64) (drawing, float64, float64, error) {
	d, err := symbol(l.JAN, listPad+11*module, listPad, barHeight)
	if err != nil {
		return d, 0, 0, err
	}
	d.texts = append(d.texts, text{l.Name, listWidth / 2, listPad + barHeight + belowBars + 4.2, nameSize, listWidth - 2*listPad})
	for i := range d.bars {
		r := &d.bars[i]
		r.x, r.y, r.w, r.h = r.x*scale, r.y*scale, r.w*scale, r.h*scale
	}
	for i := range d.texts {
		t := &d.texts[i]
		t.centerX, t.baseline, t.size, t.maxWidth = t.centerX*scale, t.baseline*scale, t.size*scale, t.maxWidth*scale
	}
	return d, listWidth * scale, listHeight * scale, nil
}

// ListPDF writes the tools as a list to print on A4, as many per page as fit.
// scale is the size of the barcodes, 1 being the standard size.
func ListPDF(w io.Writer, labels []Label, scale float64) error {
	return pdfDocument(w, func(next func() canvas) error { return drawList(labels, scale, next) })
}

// drawList puts the list on pages, taking one from next for each.
func drawList(labels []Label, scale float64, next func() canvas) error {
	if len(labels) == 0 {
		return errors.New("印刷する工具を選んでください")
	}
	if scale < minScale || scale > maxScale {
		return errors.New("大きさは80%から200%の間にしてください")
	}

	var p canvas
	var cols, rows int
	for i, l := range labels {
		d, width, height, err := listEntry(l, scale)
		if err != nil {
			return err
		}
		if i == 0 {
			cols = int((pageWidth - 2*listMargin + listGap) / (width + listGap))
			rows = int((pageHeight - 2*listMargin + listGap) / (height + listGap))
		}
		n := i % (cols * rows)
		if n == 0 {
			p = next()
		}
		left := (pageWidth - float64(cols)*(width+listGap) + listGap) / 2
		ox := left + float64(n%cols)*(width+listGap)
		oy := listMargin + float64(n/cols)*(height+listGap)
		p.frame(rect{ox, oy, width, height})
		if err := p.draw(d, ox, oy); err != nil {
			return err
		}
	}
	return nil
}
