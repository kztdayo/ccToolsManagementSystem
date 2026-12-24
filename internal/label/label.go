// Package label draws tool labels: name, JAN barcode and the 13 digits, at the
// standard size (magnification 1.0, 37.29 mm wide).
package label

import (
	"errors"
	"math"

	"github.com/boombuler/barcode/ean"

	"cctools/internal/jan"
)

const (
	module      = 0.33         // width of the narrowest bar, mm
	symbolWidth = 113 * module // including both quiet zones
	barHeight   = 22.85        // standard bar height
	guardExtra  = 5 * module   // how far the guard bars reach below
	belowBars   = 3.3          // room for the digits
	nameRoom    = 5.5          // room for the tool name
	digitSize   = 3.2
	nameSize    = 4.0

	pageWidth  = 210.0 // A4, mm
	pageHeight = 297.0
)

// Label is one sticker.
type Label struct {
	Name string
	JAN  string
}

// Sheet describes a sheet of A4 sticker paper. Sizes are in millimetres.
type Sheet struct {
	Cols        int     `json:"cols"`
	Rows        int     `json:"rows"`
	LabelWidth  float64 `json:"labelWidth"`
	LabelHeight float64 `json:"labelHeight"`
	MarginTop   float64 `json:"marginTop"`
	MarginLeft  float64 `json:"marginLeft"`
}

// DefaultSheet is A4 with 24 labels.
func DefaultSheet() Sheet {
	return Sheet{Cols: 3, Rows: 8, LabelWidth: 66, LabelHeight: 33.9, MarginTop: 12.9, MarginLeft: 6}
}

// Validate checks that the labels hold a barcode and fit on the page.
func (s Sheet) Validate() error {
	switch {
	case s.Cols < 1 || s.Rows < 1:
		return errors.New("列数と行数は1以上にしてください")
	case s.LabelWidth < 38 || s.LabelHeight < 30:
		return errors.New("ラベルは幅38mm以上、高さ30mm以上が必要です")
	case s.MarginTop < 0 || s.MarginLeft < 0:
		return errors.New("余白は0以上にしてください")
	case s.MarginLeft+float64(s.Cols)*s.LabelWidth > pageWidth+0.01:
		return errors.New("横がA4の幅（210mm）を超えます")
	case s.MarginTop+float64(s.Rows)*s.LabelHeight > pageHeight+0.01:
		return errors.New("縦がA4の高さ（297mm）を超えます")
	}
	return nil
}

type rect struct{ x, y, w, h float64 }

type text struct {
	s        string
	centerX  float64
	baseline float64
	size     float64
	maxWidth float64
}

// drawing is one label in its own coordinates (mm, y downwards).
type drawing struct {
	bars  []rect
	texts []text
}

func isGuard(i int) bool { return i < 3 || (i >= 45 && i < 50) || i >= 92 }

// symbol draws the bars of a code, the first one at x0, with the digits below.
func symbol(number string, x0, top, height float64) (drawing, error) {
	var d drawing
	if !jan.IsToolCode(number) {
		return d, errors.New("工具コードが正しくありません: " + number)
	}
	code, err := ean.Encode(number)
	if err != nil {
		return d, err
	}

	dark := func(i int) bool {
		r, _, _, _ := code.At(i, 0).RGBA()
		return r == 0
	}
	for i := 0; i < code.Bounds().Dx(); i++ {
		if !dark(i) {
			continue
		}
		j := i + 1
		for j < code.Bounds().Dx() && dark(j) && isGuard(j) == isGuard(i) {
			j++
		}
		h := height
		if isGuard(i) {
			h += guardExtra
		}
		d.bars = append(d.bars, rect{x0 + float64(i)*module, top, float64(j-i) * module, h})
		i = j - 1
	}

	digit := func(i int, modules float64) {
		d.texts = append(d.texts, text{string(number[i]), x0 + modules*module, top + height + 3.0, digitSize, 0})
	}
	digit(0, -4)
	for k := range 6 {
		digit(1+k, 3+7*float64(k)+3.5)
		digit(7+k, 50+7*float64(k)+3.5)
	}
	return d, nil
}

// layout draws one sticker: the name above the barcode.
func layout(l Label, s Sheet) (drawing, error) {
	// Snapping to whole modules keeps every bar the same number of pixels.
	left := math.Round((s.LabelWidth-symbolWidth)/2/module) * module
	height := min(barHeight, s.LabelHeight-10)
	top := max(0, (s.LabelHeight-nameRoom-height-belowBars)/2) + nameRoom

	d, err := symbol(l.JAN, left+11*module, top, height)
	if err != nil {
		return d, err
	}
	d.texts = append(d.texts, text{l.Name, s.LabelWidth / 2, top - 1.2, nameSize, s.LabelWidth - 3})
	return d, nil
}
