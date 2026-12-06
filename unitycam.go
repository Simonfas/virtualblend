package main

// Unity Capture consumes bottom-up RGBA8 pixels; our capture sources produce top-down BGR24.
func unityRGBA(dst, src []byte, w, h int) {
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := (y*w + x) * 3
			j := ((h-1-y)*w + x) * 4
			dst[j], dst[j+1], dst[j+2], dst[j+3] = src[i+2], src[i+1], src[i], 255
		}
	}
}
