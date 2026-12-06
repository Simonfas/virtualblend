package main

import (
	"bufio"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"strconv"
	"strings"
)

type VideoFilter struct {
	Kind    string
	Enabled bool
	Values  [4]string
	File    string
}
type filterSpec struct {
	Name             string
	Labels, Defaults [4]string
	File             bool
}

var filterSpecs = []filterSpec{
	{"Chroma Key", [4]string{"Key color (#RRGGBB)", "Similarity (0-255)", "Smoothness (0-255)"}, [4]string{"#00ff00", "70", "35"}, false},
	{"Color Key", [4]string{"Key color (#RRGGBB)", "Similarity (0-255)", "Smoothness (0-255)"}, [4]string{"#00ff00", "60", "20"}, false},
	{"Color Correction", [4]string{"Brightness (-100..100)", "Contrast (0..300 %)", "Saturation (0..300 %)", "Gamma (0.1..5)"}, [4]string{"0", "100", "100", "1"}, false},
	{"Crop / Pad", [4]string{"Left px (+crop / -pad)", "Top px (+crop / -pad)", "Right px (+crop / -pad)", "Bottom px (+crop / -pad)"}, [4]string{"0", "0", "0", "0"}, false},
	{"Scaling / Aspect Ratio", [4]string{"Width (%)", "Height (%)", "Horizontal offset (px)", "Vertical offset (px)"}, [4]string{"100", "100", "0", "0"}, false},
	{"Luma Key", [4]string{"Minimum luma (0-255)", "Maximum luma (0-255)", "Smoothness (0-255)"}, [4]string{"25", "255", "15"}, false},
	{"Render Delay", [4]string{"Delay (ms, max 1000)"}, [4]string{"100"}, false},
	{"Scroll", [4]string{"Horizontal (px/sec)", "Vertical (px/sec)"}, [4]string{"100", "0"}, false},
	{"Sharpen", [4]string{"Strength (0-200 %)"}, [4]string{"40"}, false},
	{"Apply LUT", [4]string{"Strength (0-100 %)"}, [4]string{"100"}, true},
	{"Image Mask / Blend", [4]string{"Strength (0-100 %)", "Mode (0=mask, 1=blend)"}, [4]string{"100", "0"}, true},
	{"Flip", [4]string{"Horizontal (0/1)", "Vertical (0/1)"}, [4]string{"1", "0"}, false},
}

func specFor(kind string) (filterSpec, bool) {
	for _, s := range filterSpecs {
		if s.Name == kind {
			return s, true
		}
	}
	return filterSpec{}, false
}
func defaultFilter(kind string) VideoFilter {
	s, _ := specFor(kind)
	return VideoFilter{Kind: kind, Enabled: true, Values: s.Defaults}
}

type compiledFilter struct {
	kind  string
	n     [4]float64
	key   [3]float64
	lut   *cubeLUT
	mask  image.Image
	table [256]byte
}
type cubeLUT struct {
	size int
	data [][3]float64
}

func loadCube(path string) (*cubeLUT, error) {
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil || st.Size() > 24<<20 {
		return nil, fmt.Errorf("LUT exceeds 24 MiB")
	}
	l := &cubeLUT{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		s := strings.Fields(strings.SplitN(sc.Text(), "#", 2)[0])
		if len(s) == 0 {
			continue
		}
		switch s[0] {
		case "TITLE":
			continue
		case "DOMAIN_MIN", "DOMAIN_MAX":
			expected := "0"
			if s[0] == "DOMAIN_MAX" {
				expected = "1"
			}
			if len(s) != 4 {
				return nil, fmt.Errorf("Invalid LUT domain")
			}
			for _, x := range s[1:] {
				a, e := strconv.ParseFloat(x, 64)
				b, _ := strconv.ParseFloat(expected, 64)
				if e != nil || a != b {
					return nil, fmt.Errorf("Only 0..1 LUT domains supported")
				}
			}
			continue
		case "LUT_3D_SIZE":
			if len(s) != 2 || l.size != 0 {
				return nil, fmt.Errorf("Invalid LUT size")
			}
			l.size, e = strconv.Atoi(s[1])
			if e != nil || l.size < 2 || l.size > 65 {
				return nil, fmt.Errorf("LUT size must be 2..65")
			}
			continue
		}
		if l.size == 0 || len(s) != 3 || len(l.data) >= l.size*l.size*l.size {
			return nil, fmt.Errorf("Invalid 3D .cube data")
		}
		var c [3]float64
		for i := range c {
			c[i], e = strconv.ParseFloat(s[i], 64)
			if e != nil || math.IsNaN(c[i]) || math.IsInf(c[i], 0) {
				return nil, fmt.Errorf("Invalid LUT value")
			}
		}
		l.data = append(l.data, c)
	}
	if e := sc.Err(); e != nil {
		return nil, e
	}
	if l.size == 0 || len(l.data) != l.size*l.size*l.size {
		return nil, fmt.Errorf("Incomplete 3D .cube file")
	}
	return l, nil
}
func compileVideoFilter(f VideoFilter) (compiledFilter, error) {
	c := compiledFilter{kind: f.Kind}
	s, ok := specFor(f.Kind)
	if !ok {
		return c, fmt.Errorf("Unknown filter")
	}
	for i, label := range s.Labels {
		if label == "" {
			continue
		}
		v := strings.TrimSpace(f.Values[i])
		if i == 0 && (f.Kind == "Chroma Key" || f.Kind == "Color Key") {
			v = strings.TrimPrefix(v, "#")
			n, e := strconv.ParseUint(v, 16, 24)
			if e != nil || len(v) != 6 {
				return c, fmt.Errorf("Use #RRGGBB for key color")
			}
			c.key = [3]float64{float64(n & 255), float64(n >> 8 & 255), float64(n >> 16 & 255)}
			continue
		}
		x, e := strconv.ParseFloat(v, 64)
		if e != nil || math.IsNaN(x) || math.IsInf(x, 0) || math.Abs(x) > 100000 {
			return c, fmt.Errorf("Invalid value for %s", label)
		}
		c.n[i] = x
	}
	n := c.n
	between := func(x, a, b float64) bool { return x >= a && x <= b }
	valid := true
	switch f.Kind {
	case "Chroma Key", "Color Key":
		valid = between(n[1], 0, 255) && between(n[2], 0, 255)
	case "Color Correction":
		valid = between(n[0], -100, 100) && between(n[1], 0, 300) && between(n[2], 0, 300) && between(n[3], .1, 5)
		if valid {
			for i := range c.table {
				v := clamp01((float64(i)/255-.5)*n[1]/100 + .5 + n[0]/100)
				c.table[i] = toByte(math.Pow(v, 1/n[3]) * 255)
			}
		}
	case "Crop / Pad":
		for _, x := range n {
			valid = valid && between(x, -4096, 4096)
		}
	case "Scaling / Aspect Ratio":
		valid = between(n[0], 1, 500) && between(n[1], 1, 500) && between(n[2], -8192, 8192) && between(n[3], -8192, 8192)
	case "Luma Key":
		valid = between(n[0], 0, 255) && between(n[1], n[0], 255) && between(n[2], 0, 255)
	case "Render Delay":
		valid = between(n[0], 0, 1000)
	case "Scroll":
		valid = between(n[0], -4000, 4000) && between(n[1], -4000, 4000)
	case "Sharpen":
		valid = between(n[0], 0, 200)
	case "Apply LUT":
		valid = between(n[0], 0, 100)
		if valid {
			var e error
			c.lut, e = loadCube(f.File)
			if e != nil {
				return c, e
			}
		}
	case "Image Mask / Blend":
		valid = between(n[0], 0, 100) && (n[1] == 0 || n[1] == 1)
		if valid {
			file, e := os.Open(f.File)
			if e != nil {
				return c, e
			}
			defer file.Close()
			conf, _, e := image.DecodeConfig(file)
			if e != nil || conf.Width < 1 || conf.Height < 1 || int64(conf.Width)*int64(conf.Height) > 16000000 {
				return c, fmt.Errorf("Invalid or oversized image (max 16 megapixels)")
			}
			file.Seek(0, 0)
			c.mask, _, e = image.Decode(file)
			if e != nil {
				return c, e
			}
		}
	case "Flip":
		valid = (n[0] == 0 || n[0] == 1) && (n[1] == 0 || n[1] == 1)
	}
	if !valid {
		return c, fmt.Errorf("Value outside supported range")
	}
	return c, nil
}
func clamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}
func toByte(x float64) byte {
	if x < 0 {
		return 0
	}
	if x > 255 {
		return 255
	}
	return byte(x + .5)
}
func luma(b, g, r float64) float64 { return .114*b + .587*g + .299*r }
func ramp(x, threshold, smooth float64) float64 {
	if smooth == 0 {
		if x >= threshold {
			return 1
		}
		return 0
	}
	return clamp01((x - threshold) / smooth)
}
func wrapCoord(x, n int) int { return (x%n + n) % n }

type videoPipeline struct {
	filters      []compiledFilter
	scratch      []byte
	alphaScratch []byte
	budget       int
	delay        [][][]byte
	delayIndex   []int
	fps          int
}

func newVideoPipeline(filters []compiledFilter, fps int) *videoPipeline {
	return &videoPipeline{filters: filters, fps: fps, budget: 128 << 20, delay: make([][][]byte, len(filters)), delayIndex: make([]int, len(filters))}
}
func (p *videoPipeline) apply(b []byte, w, h, frame int) { p.applyAlpha(b, nil, w, h, frame) }
func (p *videoPipeline) applyAlpha(b, alpha []byte, w, h, frame int) {
	for fi, f := range p.filters {
		n := f.n
		switch f.kind {
		case "Color Correction":
			for i := 0; i < len(b); i += 3 {
				bb, g, r := float64(f.table[b[i]]), float64(f.table[b[i+1]]), float64(f.table[b[i+2]])
				y := luma(bb, g, r)
				s := n[2] / 100
				b[i], b[i+1], b[i+2] = toByte(y+(bb-y)*s), toByte(y+(g-y)*s), toByte(y+(r-y)*s)
			}
		case "Chroma Key", "Color Key", "Luma Key":
			for i := 0; i < len(b); i += 3 {
				bb, g, r := float64(b[i]), float64(b[i+1]), float64(b[i+2])
				var a float64
				if f.kind == "Luma Key" {
					y := luma(bb, g, r)
					a = ramp(y, n[0]-n[2], n[2]) * ramp(n[1]+n[2]-y, 0, n[2])
				} else {
					db, dg, dr := bb-f.key[0], g-f.key[1], r-f.key[2]
					if f.kind == "Chroma Key" {
						y := luma(db, dg, dr)
						db, dg, dr = db-y, dg-y, dr-y
					}
					a = ramp(math.Sqrt((db*db+dg*dg+dr*dr)/3), n[1], n[2])
				}
				if alpha != nil {
					alpha[i/3] = toByte(float64(alpha[i/3]) * a)
				} else {
					b[i], b[i+1], b[i+2] = toByte(bb*a), toByte(g*a), toByte(r*a)
				}
			}
		case "Crop / Pad", "Scaling / Aspect Ratio", "Scroll", "Flip", "Sharpen":
			if len(p.scratch) != len(b) {
				p.scratch = make([]byte, len(b))
			}
			copy(p.scratch, b)
			src := p.scratch
			if alpha != nil {
				if len(p.alphaScratch) != len(alpha) {
					p.alphaScratch = make([]byte, len(alpha))
				}
				copy(p.alphaScratch, alpha)
			}
			for y := 0; y < h; y++ {
				for x := 0; x < w; x++ {
					i := (y*w + x) * 3
					sx, sy := x, y
					switch f.kind {
					case "Crop / Pad":
						cw, ch := w-int(n[0])-int(n[2]), h-int(n[1])-int(n[3])
						if cw <= 0 || ch <= 0 {
							clear(b)
							clear(alpha)
							return
						}
						sx = int(n[0]) + x*cw/w
						sy = int(n[1]) + y*ch/h
					case "Scaling / Aspect Ratio":
						sx = int(math.Floor((float64(x)-float64(w)/2-n[2])*100/n[0] + float64(w)/2))
						sy = int(math.Floor((float64(y)-float64(h)/2-n[3])*100/n[1] + float64(h)/2))
					case "Scroll":
						sx = wrapCoord(x+int(float64(frame)*n[0]/float64(p.fps)), w)
						sy = wrapCoord(y+int(float64(frame)*n[1]/float64(p.fps)), h)
					case "Flip":
						if n[0] == 1 {
							sx = w - 1 - x
						}
						if n[1] == 1 {
							sy = h - 1 - y
						}
					case "Sharpen":
						if x > 0 && x < w-1 && y > 0 && y < h-1 {
							for c := 0; c < 3; c++ {
								v := float64(src[i+c])
								avg := (float64(src[i+c-3]) + float64(src[i+c+3]) + float64(src[i+c-w*3]) + float64(src[i+c+w*3])) / 4
								b[i+c] = toByte(v + (v-avg)*n[0]/100)
							}
						}
						continue
					}
					if sx < 0 || sy < 0 || sx >= w || sy >= h {
						clear(b[i : i+3])
						if alpha != nil {
							alpha[i/3] = 0
						}
					} else {
						j := (sy*w + sx) * 3
						copy(b[i:i+3], src[j:j+3])
						if alpha != nil {
							alpha[i/3] = p.alphaScratch[j/3]
						}
					}
				}
			}
		case "Render Delay":
			count := int(math.Round(n[0] * float64(p.fps) / 1000))
			if count < 1 {
				continue
			}
			delayFilters := 0
			for _, filter := range p.filters {
				if filter.kind == "Render Delay" {
					delayFilters++
				}
			}
			budget := p.budget / max(1, delayFilters)
			frameBytes := len(b) + len(alpha)
			if count*frameBytes > budget {
				count = budget / frameBytes
			}
			if count < 1 {
				continue
			}
			if len(p.delay[fi]) < count {
				p.delay[fi] = append(p.delay[fi], append(append([]byte(nil), b...), alpha...))
				clear(b)
				clear(alpha)
			} else {
				slot := p.delay[fi][p.delayIndex[fi]]
				for i := range b {
					b[i], slot[i] = slot[i], b[i]
				}
				for i := range alpha {
					alpha[i], slot[len(b)+i] = slot[len(b)+i], alpha[i]
				}
				p.delayIndex[fi] = (p.delayIndex[fi] + 1) % count
			}
		case "Apply LUT":
			s := f.lut.size
			a := n[0] / 100
			for i := 0; i < len(b); i += 3 {
				bb, g, r := int(b[i]), int(b[i+1]), int(b[i+2])
				k := ((bb*(s-1)+127)/255*s+(g*(s-1)+127)/255)*s + (r*(s-1)+127)/255
				c := f.lut.data[k]
				b[i], b[i+1], b[i+2] = toByte(float64(bb)*(1-a)+c[2]*255*a), toByte(float64(g)*(1-a)+c[1]*255*a), toByte(float64(r)*(1-a)+c[0]*255*a)
			}
		case "Image Mask / Blend":
			bounds := f.mask.Bounds()
			a := n[0] / 100
			for y := 0; y < h; y++ {
				for x := 0; x < w; x++ {
					i := (y*w + x) * 3
					r, g, bb, imageAlpha := f.mask.At(bounds.Min.X+x*bounds.Dx()/w, bounds.Min.Y+y*bounds.Dy()/h).RGBA()
					if n[1] == 0 {
						v := 1 - a + a*luma(float64(bb), float64(g), float64(r))/65535
						if alpha != nil {
							alpha[i/3] = toByte(float64(alpha[i/3]) * v)
						} else {
							for c := 0; c < 3; c++ {
								b[i+c] = toByte(float64(b[i+c]) * v)
							}
						}
					} else {
						opacity := a * float64(imageAlpha) / 65535
						for c, v := range []uint32{bb, g, r} {
							b[i+c] = toByte(float64(b[i+c])*(1-opacity) + float64(v)/257*a)
						}
					}
				}
			}
		}
	}
}
