package main

import (
	"bytes"
	"testing"
)

func TestSceneBounds(t *testing.T) {
	r := normalizeLayer(LayerRect{990, -20, 500, 500})
	if r != (LayerRect{500, 0, 500, 500}) {
		t.Fatal(r)
	}
	x, y, w, h := r.pixels(1920, 1080)
	if x != 960 || y != 0 || w != 960 || h != 540 {
		t.Fatal(x, y, w, h)
	}
}
func TestScenePlacement(t *testing.T) {
	dst := bytes.Repeat([]byte{10, 20, 30}, 4)
	blendLayer(dst, 2, 2, []byte{0, 0, 255}, []byte{255}, 1, 1, LayerRect{500, 500, 500, 500}, 100)
	if !bytes.Equal(dst, []byte{10, 20, 30, 10, 20, 30, 10, 20, 30, 0, 0, 255}) {
		t.Fatal(dst)
	}
}
func TestSceneOpacity(t *testing.T) {
	dst := []byte{100, 100, 100}
	blendLayer(dst, 1, 1, []byte{200, 0, 100}, []byte{255}, 1, 1, LayerRect{0, 0, 1000, 1000}, 50)
	if !bytes.Equal(dst, []byte{150, 50, 100}) {
		t.Fatal(dst)
	}
}
func TestSceneLayerOrder(t *testing.T) {
	dst := []byte{0, 0, 0}
	r := LayerRect{0, 0, 1000, 1000}
	blendLayer(dst, 1, 1, []byte{0, 0, 255}, []byte{255}, 1, 1, r, 100)
	blendLayer(dst, 1, 1, []byte{255, 0, 0}, []byte{255}, 1, 1, r, 100)
	if !bytes.Equal(dst, []byte{255, 0, 0}) {
		t.Fatal(dst)
	}
}
func TestSceneChromaRevealWebcam(t *testing.T) {
	src := []byte{0, 255, 0, 0, 0, 255}
	alpha := []byte{255, 255}
	c, e := compileVideoFilter(defaultFilter("Chroma Key"))
	if e != nil {
		t.Fatal(e)
	}
	newVideoPipeline([]compiledFilter{c}, 30).applyAlpha(src, alpha, 2, 1, 0)
	dst := []byte{255, 0, 0, 255, 0, 0}
	blendLayer(dst, 2, 1, src, alpha, 2, 1, LayerRect{0, 0, 1000, 1000}, 100)
	if !bytes.Equal(dst, []byte{255, 0, 0, 0, 0, 255}) {
		t.Fatal(dst, alpha)
	}
}
func TestSceneAlphaFlip(t *testing.T) {
	src := []byte{10, 20, 30, 40, 50, 60}
	alpha := []byte{0, 255}
	c, _ := compileVideoFilter(defaultFilter("Flip"))
	newVideoPipeline([]compiledFilter{c}, 30).applyAlpha(src, alpha, 2, 1, 0)
	if !bytes.Equal(alpha, []byte{255, 0}) || !bytes.Equal(src, []byte{40, 50, 60, 10, 20, 30}) {
		t.Fatal(src, alpha)
	}
}
func TestSceneDelayKeepsAlpha(t *testing.T) {
	c, _ := compileVideoFilter(defaultFilter("Render Delay"))
	p := newVideoPipeline([]compiledFilter{c}, 10)
	b := []byte{1, 2, 3}
	a := []byte{127}
	p.applyAlpha(b, a, 1, 1, 0)
	if a[0] != 0 {
		t.Fatal(a)
	}
	b = []byte{4, 5, 6}
	a[0] = 255
	p.applyAlpha(b, a, 1, 1, 1)
	if a[0] != 127 || !bytes.Equal(b, []byte{1, 2, 3}) {
		t.Fatal(b, a)
	}
}
func TestSceneTransparentBlack(t *testing.T) {
	dst := []byte{255, 255, 255}
	blendLayer(dst, 1, 1, []byte{0, 0, 0}, []byte{255}, 1, 1, LayerRect{0, 0, 1000, 1000}, 100)
	if !bytes.Equal(dst, []byte{0, 0, 0}) {
		t.Fatal(dst)
	}
	dst = []byte{255, 255, 255}
	blendLayer(dst, 1, 1, []byte{0, 0, 0}, []byte{0}, 1, 1, LayerRect{0, 0, 1000, 1000}, 100)
	if !bytes.Equal(dst, []byte{255, 255, 255}) {
		t.Fatal(dst)
	}
}
