package main

// cameraPattern fills a packed top-down BGR24 frame with color bars and a moving white marker.
func cameraPattern(b []byte, w, h, frame int) {
	colors := [][3]byte{{255, 255, 255}, {0, 255, 255}, {255, 255, 0}, {0, 255, 0}, {255, 0, 255}, {0, 0, 255}, {255, 0, 0}, {0, 0, 0}}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := (y*w + x) * 3
			c := colors[x*len(colors)/w]
			if y >= h*3/4 {
				c = [3]byte{24, 24, 24}
				if x >= frame%w && x < frame%w+max(4, w/16) {
					c = [3]byte{255, 255, 255}
				}
			}
			copy(b[i:i+3], c[:])
		}
	}
}
