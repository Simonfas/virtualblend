package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func applyOne(t *testing.T, f VideoFilter, b []byte, w, h int) {
	t.Helper()
	c, e := compileVideoFilter(f)
	if e != nil {
		t.Fatal(e)
	}
	newVideoPipeline([]compiledFilter{c}, 30).apply(b, w, h, 0)
}
func TestVideoChromaKey(t *testing.T) {
	b := []byte{0, 255, 0, 0, 0, 255}
	applyOne(t, defaultFilter("Chroma Key"), b, 2, 1)
	if !bytes.Equal(b, []byte{0, 0, 0, 0, 0, 255}) {
		t.Fatal(b)
	}
}
func TestVideoColorCorrection(t *testing.T) {
	b := []byte{0, 0, 255}
	f := defaultFilter("Color Correction")
	f.Values[2] = "0"
	applyOne(t, f, b, 1, 1)
	if !bytes.Equal(b, []byte{76, 76, 76}) {
		t.Fatal(b)
	}
}
func TestVideoFlip(t *testing.T) {
	b := []byte{1, 2, 3, 4, 5, 6}
	applyOne(t, defaultFilter("Flip"), b, 2, 1)
	if !bytes.Equal(b, []byte{4, 5, 6, 1, 2, 3}) {
		t.Fatal(b)
	}
}
func TestVideoCrop(t *testing.T) {
	b := []byte{1, 2, 3, 4, 5, 6}
	f := defaultFilter("Crop / Pad")
	f.Values[0] = "1"
	applyOne(t, f, b, 2, 1)
	if !bytes.Equal(b, []byte{4, 5, 6, 4, 5, 6}) {
		t.Fatal(b)
	}
}
func TestVideoDelay(t *testing.T) {
	f := defaultFilter("Render Delay")
	f.Values[0] = "100"
	c, e := compileVideoFilter(f)
	if e != nil {
		t.Fatal(e)
	}
	p := newVideoPipeline([]compiledFilter{c}, 10)
	b := []byte{1, 2, 3}
	p.apply(b, 1, 1, 0)
	if !bytes.Equal(b, []byte{0, 0, 0}) {
		t.Fatal(b)
	}
	b = []byte{4, 5, 6}
	p.apply(b, 1, 1, 1)
	if !bytes.Equal(b, []byte{1, 2, 3}) {
		t.Fatal(b)
	}
}
func TestVideoLUT(t *testing.T) {
	p := filepath.Join(t.TempDir(), "test.cube")
	os.WriteFile(p, []byte("LUT_3D_SIZE 2\n0 0 0\n1 0 0\n0 1 0\n1 1 0\n0 0 1\n1 0 1\n0 1 1\n1 1 1\n"), 0600)
	f := defaultFilter("Apply LUT")
	f.File = p
	b := []byte{255, 0, 255}
	applyOne(t, f, b, 1, 1)
	if !bytes.Equal(b, []byte{255, 0, 255}) {
		t.Fatal(b)
	}
}
func TestVideoMask(t *testing.T) {
	p := filepath.Join(t.TempDir(), "mask.png")
	i := image.NewRGBA(image.Rect(0, 0, 1, 1))
	i.Set(0, 0, color.RGBA{0, 0, 0, 255})
	o, e := os.Create(p)
	if e != nil {
		t.Fatal(e)
	}
	png.Encode(o, i)
	o.Close()
	f := defaultFilter("Image Mask / Blend")
	f.File = p
	b := []byte{255, 255, 255}
	applyOne(t, f, b, 1, 1)
	if !bytes.Equal(b, []byte{0, 0, 0}) {
		t.Fatal(b)
	}
}
func TestVideoValidation(t *testing.T) {
	f := defaultFilter("Color Correction")
	f.Values[3] = "NaN"
	if _, e := compileVideoFilter(f); e == nil {
		t.Fatal("accepted NaN")
	}
	f.Values[3] = "0"
	if _, e := compileVideoFilter(f); e == nil {
		t.Fatal("accepted zero gamma")
	}
}
func TestVideoFilterOrder(t *testing.T) {
	f := defaultFilter("Flip")
	c, _ := compileVideoFilter(f)
	crop := defaultFilter("Crop / Pad")
	crop.Values[0] = "1"
	d, _ := compileVideoFilter(crop)
	b := []byte{1, 2, 3, 4, 5, 6}
	newVideoPipeline([]compiledFilter{c, d}, 30).apply(b, 2, 1, 0)
	if !bytes.Equal(b, []byte{1, 2, 3, 1, 2, 3}) {
		t.Fatal(b)
	}
}
