package main

// LayerRect uses tenths of a percent of the output canvas. Keeping geometry
// independent of resolution makes scenes reusable across output sizes.
type LayerRect struct{ X, Y, W, H int }

func sceneClamp(v, lo, hi int) int { return max(lo, min(hi, v)) }
func normalizeLayer(r LayerRect) LayerRect {
	r.W = sceneClamp(r.W, 10, 1000)
	r.H = sceneClamp(r.H, 10, 1000)
	r.X = sceneClamp(r.X, 0, 1000-r.W)
	r.Y = sceneClamp(r.Y, 0, 1000-r.H)
	return r
}
func (r LayerRect) pixels(w, h int) (x, y, dw, dh int) {
	r = normalizeLayer(r)
	x = r.X * w / 1000
	y = r.Y * h / 1000
	dw = max(1, (r.X+r.W)*w/1000-x)
	dh = max(1, (r.Y+r.H)*h/1000-y)
	return
}
func blendLayer(dst []byte, w, h int, src, alpha []byte, sw, sh int, r LayerRect, opacity int) {
	if w <= 0 || h <= 0 || sw <= 0 || sh <= 0 || len(dst) != w*h*3 || len(src) != sw*sh*3 || len(alpha) != sw*sh {
		return
	}
	x, y, dw, dh := r.pixels(w, h)
	opacity = sceneClamp(opacity, 0, 100)
	for dy := 0; dy < dh && y+dy < h; dy++ {
		for dx := 0; dx < dw && x+dx < w; dx++ {
			s := dy*sh/dh*sw + dx*sw/dw
			a := int(alpha[s]) * opacity / 100
			if a == 0 {
				continue
			}
			d := ((y+dy)*w + x + dx) * 3
			if a == 255 {
				copy(dst[d:d+3], src[s*3:s*3+3])
				continue
			}
			for c := 0; c < 3; c++ {
				dst[d+c] = byte((int(src[s*3+c])*a + int(dst[d+c])*(255-a) + 127) / 255)
			}
		}
	}
}
