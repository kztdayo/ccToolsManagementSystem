// Package xlsx writes the one kind of workbook the system needs: a sheet of
// text with a picture at the end of each row.
package xlsx

import (
	"archive/zip"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"strings"
)

// Column is a heading and a width in characters.
type Column struct {
	Title string
	Width float64
}

// Row is text cells from the left, then a PNG picture in the next column.
type Row struct {
	Cells   []string
	Picture []byte
}

const (
	emuPerMM = 36000 // Excel's unit of length for pictures
	gapMM    = 1     // between a picture and the edges of its cell

	head      = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"
	main      = `http://schemas.openxmlformats.org/spreadsheetml/2006/main`
	relations = `http://schemas.openxmlformats.org/officeDocument/2006/relationships`
	content   = `application/vnd.openxmlformats-officedocument.`
)

// Style 1 is text in the middle of its row, wrapped to its column; style 2 is
// the same in bold. Format 49 is "text", so that a code stays as typed when its
// cell is edited.
const styles = head + `<styleSheet xmlns="` + main + `">` +
	`<fonts count="2">` +
	`<font><sz val="11"/><name val="游ゴシック"/><family val="3"/><charset val="128"/></font>` +
	`<font><b/><sz val="11"/><name val="游ゴシック"/><family val="3"/><charset val="128"/></font>` +
	`</fonts>` +
	`<fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills>` +
	`<borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders>` +
	`<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>` +
	`<cellXfs count="3">` +
	`<xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/>` +
	`<xf numFmtId="49" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1" applyAlignment="1"><alignment vertical="center" wrapText="1"/></xf>` +
	`<xf numFmtId="49" fontId="1" fillId="0" borderId="0" xfId="0" applyNumberFormat="1" applyFont="1" applyAlignment="1"><alignment vertical="center" wrapText="1"/></xf>` +
	`</cellXfs>` +
	`<cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles>` +
	`</styleSheet>`

func escape(s string) string {
	var b strings.Builder
	xml.EscapeText(&b, []byte(s)) // a Builder never fails
	return b.String()
}

// links is a part that names the other parts a part uses, as rId1, rId2, ...
func links(kindAndTarget ...[2]string) string {
	var b strings.Builder
	b.WriteString(head + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
	for i, l := range kindAndTarget {
		fmt.Fprintf(&b, `<Relationship Id="rId%d" Type="%s/%s" Target="%s"/>`, i+1, relations, l[0], l[1])
	}
	b.WriteString(`</Relationships>`)
	return b.String()
}

// Write writes a workbook of one sheet. Each picture is shown width × height
// millimetres. There can be up to 26 columns.
func Write(w io.Writer, sheet string, columns []Column, rows []Row, width, height float64) error {
	cx, cy := int(math.Round(width*emuPerMM)), int(math.Round(height*emuPerMM))
	rowPoints := (height + 2*gapMM) * 72 / 25.4

	var cells, anchors strings.Builder
	var pictures [][]byte
	cell := func(column, row, style int, text string) {
		fmt.Fprintf(&cells, `<c r="%c%d" s="%d" t="inlineStr"><is><t xml:space="preserve">%s</t></is></c>`,
			'A'+column, row, style, escape(text))
	}
	cells.WriteString(`<row r="1">`)
	for i, c := range columns {
		cell(i, 1, 2, c.Title)
	}
	cells.WriteString(`</row>`)
	for i, r := range rows {
		number := i + 2
		fmt.Fprintf(&cells, `<row r="%d" ht="%.2f" customHeight="1">`, number, rowPoints)
		for column, text := range r.Cells {
			cell(column, number, 1, text)
		}
		cells.WriteString(`</row>`)
		if len(r.Picture) == 0 {
			continue
		}
		pictures = append(pictures, r.Picture)
		n := len(pictures)
		// Anchored to its cell by one corner, so that its size stays as given.
		fmt.Fprintf(&anchors, `<xdr:oneCellAnchor>`+
			`<xdr:from><xdr:col>%d</xdr:col><xdr:colOff>%d</xdr:colOff><xdr:row>%d</xdr:row><xdr:rowOff>%d</xdr:rowOff></xdr:from>`+
			`<xdr:ext cx="%d" cy="%d"/>`+
			`<xdr:pic><xdr:nvPicPr><xdr:cNvPr id="%d" name="picture %d"/><xdr:cNvPicPr><a:picLocks noChangeAspect="1"/></xdr:cNvPicPr></xdr:nvPicPr>`+
			`<xdr:blipFill><a:blip r:embed="rId%d"/><a:stretch><a:fillRect/></a:stretch></xdr:blipFill>`+
			`<xdr:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="%d" cy="%d"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></xdr:spPr>`+
			`</xdr:pic><xdr:clientData/></xdr:oneCellAnchor>`,
			len(r.Cells), gapMM*emuPerMM, number-1, gapMM*emuPerMM, cx, cy, n+1, n, n, cx, cy)
	}

	var cols strings.Builder
	for i, c := range columns {
		fmt.Fprintf(&cols, `<col min="%d" max="%d" width="%g" customWidth="1"/>`, i+1, i+1, c.Width)
	}

	types := head + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
		`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
		`<Default Extension="xml" ContentType="application/xml"/>` +
		`<Default Extension="png" ContentType="image/png"/>` +
		`<Override PartName="/xl/workbook.xml" ContentType="` + content + `spreadsheetml.sheet.main+xml"/>` +
		`<Override PartName="/xl/worksheets/sheet1.xml" ContentType="` + content + `spreadsheetml.worksheet+xml"/>` +
		`<Override PartName="/xl/styles.xml" ContentType="` + content + `spreadsheetml.styles+xml"/>`
	drawing := ""
	if len(pictures) > 0 {
		types += `<Override PartName="/xl/drawings/drawing1.xml" ContentType="` + content + `drawing+xml"/>`
		drawing = `<drawing r:id="rId1"/>`
	}

	// Excel needs the view: without it, it draws the rows at four fifths of
	// their height.
	parts := [][2]string{
		{"[Content_Types].xml", types + `</Types>`},
		{"_rels/.rels", links([2]string{"officeDocument", "xl/workbook.xml"})},
		{"xl/workbook.xml", head + `<workbook xmlns="` + main + `" xmlns:r="` + relations + `">` +
			`<bookViews><workbookView/></bookViews><sheets><sheet name="` + escape(sheet) + `" sheetId="1" r:id="rId1"/></sheets></workbook>`},
		{"xl/_rels/workbook.xml.rels", links(
			[2]string{"worksheet", "worksheets/sheet1.xml"}, [2]string{"styles", "styles.xml"})},
		{"xl/styles.xml", styles},
		{"xl/worksheets/sheet1.xml", head + `<worksheet xmlns="` + main + `" xmlns:r="` + relations + `">` +
			`<sheetPr><pageSetUpPr fitToPage="1"/></sheetPr>` +
			`<sheetViews><sheetView workbookViewId="0"/></sheetViews>` +
			`<cols>` + cols.String() + `</cols><sheetData>` + cells.String() + `</sheetData>` +
			`<pageMargins left="0.5" right="0.5" top="0.6" bottom="0.6" header="0.3" footer="0.3"/>` +
			// A4, shrunk if needed to one page across and as long as it takes.
			`<pageSetup paperSize="9" orientation="portrait" fitToWidth="1" fitToHeight="0"/>` +
			drawing + `</worksheet>`},
	}
	if len(pictures) > 0 {
		media := make([][2]string, len(pictures))
		for i, p := range pictures {
			name := fmt.Sprintf("image%d.png", i+1)
			media[i] = [2]string{"image", "../media/" + name}
			parts = append(parts, [2]string{"xl/media/" + name, string(p)})
		}
		parts = append(parts,
			[2]string{"xl/worksheets/_rels/sheet1.xml.rels", links([2]string{"drawing", "../drawings/drawing1.xml"})},
			[2]string{"xl/drawings/drawing1.xml", head +
				`<xdr:wsDr xmlns:xdr="http://schemas.openxmlformats.org/drawingml/2006/spreadsheetDrawing"` +
				` xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="` + relations + `">` +
				anchors.String() + `</xdr:wsDr>`},
			[2]string{"xl/drawings/_rels/drawing1.xml.rels", links(media...)},
		)
	}

	z := zip.NewWriter(w)
	for _, p := range parts {
		f, err := z.Create(p[0])
		if err != nil {
			return err
		}
		if _, err := io.WriteString(f, p[1]); err != nil {
			return err
		}
	}
	return z.Close()
}
