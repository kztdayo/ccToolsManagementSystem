package label

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func labels(n int) []Label {
	out := make([]Label, n)
	for i := range out {
		out[i] = Label{Name: "電動ドライバー", JAN: "2000000100012"}
	}
	return out
}

func TestPDFFillsOnePagePerSheet(t *testing.T) {
	for n, pages := range map[int]string{1: "/Count 1", 24: "/Count 1", 25: "/Count 2"} {
		var buf bytes.Buffer
		if err := PDF(&buf, labels(n), DefaultSheet()); err != nil {
			t.Fatal(err)
		}
		if !bytes.HasPrefix(buf.Bytes(), []byte("%PDF-")) || !bytes.Contains(buf.Bytes(), []byte(pages)) {
			t.Errorf("%d labels: want %s", n, pages)
		}
		// Printing must default to 100%.
		if !bytes.Contains(buf.Bytes(), []byte("/PrintScaling /None")) {
			t.Error("print scaling is not disabled")
		}
		if out := os.Getenv("CCTOOLS_SAMPLE_DIR"); out != "" && n == 25 {
			os.WriteFile(filepath.Join(out, "labels.pdf"), buf.Bytes(), 0o600)
		}
	}
}

func TestPNGIsPrintedAtStandardSize(t *testing.T) {
	data, err := PNG(labels(1)[0], DefaultSheet())
	if err != nil {
		t.Fatal(err)
	}
	if out := os.Getenv("CCTOOLS_SAMPLE_DIR"); out != "" {
		os.WriteFile(filepath.Join(out, "label.png"), data, 0o600)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	// 66 x 33.9 mm at 8 px per 0.33 mm module.
	if b := img.Bounds(); b.Dx() != 1600 || b.Dy() != 822 {
		t.Fatalf("size = %v", b.Size())
	}
	i := bytes.Index(data, []byte("pHYs"))
	if i < 0 || binary.BigEndian.Uint32(data[i+4:]) != 24242 {
		t.Fatal("resolution is missing")
	}
	// The start guard is bar, space, bar, each exactly one module wide.
	runs := darkRuns(img, img.Bounds().Dy()/2)
	if len(runs) != 30 || runs[0].width != 8 || runs[1].start-runs[0].start != 16 {
		t.Fatalf("bars = %d, first = %+v", len(runs), runs[:2])
	}
	// Left and right quiet zones are kept.
	if runs[0].start < 11*8 || img.Bounds().Dx()-(runs[29].start+runs[29].width) < 7*8 {
		t.Fatal("quiet zone too small")
	}
}

type run struct{ start, width int }

func darkRuns(img image.Image, y int) []run {
	var runs []run
	inRun := false
	for x := range img.Bounds().Dx() {
		r, _, _, _ := img.At(x, y).RGBA()
		dark := r < 0x8000
		switch {
		case dark && !inRun:
			runs = append(runs, run{x, 1})
		case dark:
			runs[len(runs)-1].width++
		}
		inRun = dark
	}
	return runs
}

func TestRejectsBadInput(t *testing.T) {
	var buf bytes.Buffer
	if err := PDF(&buf, nil, DefaultSheet()); err == nil {
		t.Error("no labels accepted")
	}
	if err := PDF(&buf, []Label{{Name: "x", JAN: "2000000100013"}}, DefaultSheet()); err == nil {
		t.Error("wrong check digit accepted")
	}
	narrow, wide := DefaultSheet(), DefaultSheet()
	narrow.LabelWidth = 30
	wide.Cols = 4
	for _, s := range []Sheet{narrow, wide, {}} {
		if s.Validate() == nil {
			t.Errorf("accepted %+v", s)
		}
	}
}
