package main

import "fmt"

// fillBounds returns a centered, aspect-preserving rectangle covering the
// viewport. Negative offsets are intentional: the viewport clips overflow.
func fillBounds(srcW, srcH, dstW, dstH int) (x, y, w, h int) {
	if srcW <= 0 || srcH <= 0 || dstW <= 0 || dstH <= 0 {
		return 0, 0, 0, 0
	}
	w, h = dstW, dstH
	if int64(dstW)*int64(srcH) >= int64(dstH)*int64(srcW) {
		h = int((int64(dstW)*int64(srcH) + int64(srcW) - 1) / int64(srcW))
	} else {
		w = int((int64(dstH)*int64(srcW) + int64(srcH) - 1) / int64(srcH))
	}
	return (dstW - w) / 2, (dstH - h) / 2, w, h
}

// Scale to cover the output, then center-crop rather than adding black padding.
func webcamFillFilter(w, h, fps int) string {
	return fmt.Sprintf("fps=%d,scale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d,setsar=1", fps, w, h, w, h)
}
