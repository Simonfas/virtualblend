package main

import "testing"

func TestFillBounds(t *testing.T) {
	for _, c := range []struct{ sw, sh, dw, dh, x, y, w, h int }{
		{1280, 720, 620, 280, 0, -34, 620, 349},
		{640, 480, 620, 280, 0, -92, 620, 465},
		{1920, 1080, 640, 480, -107, 0, 854, 480},
		{1280, 720, 640, 360, 0, 0, 640, 360},
		{0, 720, 640, 360, 0, 0, 0, 0},
	} {
		x, y, w, h := fillBounds(c.sw, c.sh, c.dw, c.dh)
		if x != c.x || y != c.y || w != c.w || h != c.h {
			t.Fatalf("%+v: got %d,%d %dx%d", c, x, y, w, h)
		}
	}
}

func TestFillBoundsCoverage(t *testing.T) {
	for _, src := range [][2]int{{640, 480}, {1280, 720}, {1920, 1080}, {720, 1280}} {
		for _, dst := range [][2]int{{620, 280}, {640, 480}, {1280, 720}, {1, 1}} {
			x, y, w, h := fillBounds(src[0], src[1], dst[0], dst[1])
			if x > 0 || y > 0 || x+w < dst[0] || y+h < dst[1] {
				t.Fatalf("uncovered viewport: %v %v", src, dst)
			}
			if w != dst[0] && h != dst[1] {
				t.Fatal("unnecessary zoom")
			}
		}
	}
}

func TestWebcamFillFilter(t *testing.T) {
	want := "fps=30,scale=1280:720:force_original_aspect_ratio=increase,crop=1280:720,setsar=1"
	if got := webcamFillFilter(1280, 720, 30); got != want {
		t.Fatalf("got %s", got)
	}
}
