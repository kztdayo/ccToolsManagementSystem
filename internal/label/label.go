// Package label draws the JAN barcode of a tool code, at the standard size
// (magnification 1.0, 37.29 mm wide). The labels themselves are printed by
// TEPRA's software, from the digits.
package label

import (
	"errors"

	"github.com/boombuler/barcode/ean"

	"cctools/internal/jan"
)

const (
	module      = 0.33         // width of the narrowest bar, mm
	symbolWidth = 113 * module // including both quiet zones
	guardExtra  = 5 * module   // how far the guard bars reach below
)

// Label is what goes on one sticker.
type Label struct {
	Name string
	JAN  string
}

type rect struct{ x, y, w, h float64 }

func isGuard(i int) bool { return i < 3 || (i >= 45 && i < 50) || i >= 92 }

// symbol returns the bars of a code in mm (y downwards), the first one at x0.
func symbol(number string, x0, top, height float64) ([]rect, error) {
	if !jan.IsToolCode(number) {
		return nil, errors.New("工具コードが正しくありません: " + number)
	}
	code, err := ean.Encode(number)
	if err != nil {
		return nil, err
	}

	dark := func(i int) bool {
		r, _, _, _ := code.At(i, 0).RGBA()
		return r == 0
	}
	var bars []rect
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
		bars = append(bars, rect{x0 + float64(i)*module, top, float64(j-i) * module, h})
		i = j - 1
	}
	return bars, nil
}
