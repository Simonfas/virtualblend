package main

import "math"

type frame struct{ L, R float32 }
type Channel struct {
	Enabled, Mute, Mono, Locked bool
	NoiseReduction              bool
	Volume, Balance, Delay      int
}
type Config struct {
	ShowCameraDiagnostics             bool `json:"showCameraDiagnostics"`
	Mic, Desktop, Output, TestCapture string
	Channels                          [2]Channel
	Mode                              int
	Apps                              map[string]AppOption
}

func defaults() Config {
	return Config{Mode: modeAllApps, Apps: map[string]AppOption{}, Channels: [2]Channel{{Enabled: true, Volume: 100}, {Enabled: true, Volume: 100}}}
}
func sanitize(x float32) float32 {
	if math.IsNaN(float64(x)) || math.IsInf(float64(x), 0) {
		return 0
	}
	return x
}
func clip(x float32) float32 { return min(float32(1), max(float32(-1), sanitize(x))) }
func abs(x float32) float32 {
	if x < 0 {
		return -x
	}
	return x
}
func transform(x frame, c Channel) frame {
	if !c.Enabled || c.Mute {
		return frame{}
	}
	if c.Mono {
		v := (x.L + x.R) / 2
		x = frame{v, v}
	}
	g := float32(c.Volume) / 100
	b := float32(c.Balance) / 100
	x.L *= g * (1 - max(0, b))
	x.R *= g * (1 + min(0, b))
	return x
}

type resampler struct {
	prev  frame
	phase float64
	init  bool
}

func (r *resampler) push(q []frame, x frame, in, out int) []frame {
	if in == out {
		return append(q, x)
	}
	if !r.init {
		r.prev = x
		r.init = true
		r.phase = 0
		return q
	}
	step := float64(in) / float64(out)
	for r.phase < 1 {
		t := float32(r.phase)
		q = append(q, frame{r.prev.L + (x.L-r.prev.L)*t, r.prev.R + (x.R-r.prev.R)*t})
		r.phase += step
	}
	r.phase -= 1
	r.prev = x
	return q
}

type delayLine struct {
	buf []frame
	pos int
}

func (d *delayLine) apply(x frame, n int) frame {
	if n <= 0 {
		d.buf = nil
		d.pos = 0
		return x
	}
	if len(d.buf) != n {
		d.buf = make([]frame, n)
		d.pos = 0
	}
	y := d.buf[d.pos]
	d.buf[d.pos] = x
	d.pos = (d.pos + 1) % n
	return y
}
