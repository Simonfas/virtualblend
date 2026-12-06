package main

import (
	"math"
	"testing"
)

func TestControls(t *testing.T) {
	c := defaults().Channels[0]
	x := frame{.4, .2}
	if transform(x, c) != x {
		t.Fatal("default")
	}
	c.Volume = 200
	c.Balance = 100
	if v := transform(x, c); v.L != 0 || v.R != .4 {
		t.Fatal(v)
	}
	c.Balance = 0
	c.Volume = 100
	c.Mono = true
	if v := transform(x, c); math.Abs(float64(v.L-.3)) > 1e-6 || v.L != v.R {
		t.Fatal(v)
	}
	c.Mute = true
	if transform(x, c) != (frame{}) {
		t.Fatal("mute")
	}
	c.Mute = false
	c.Enabled = false
	if transform(x, c) != (frame{}) {
		t.Fatal("disabled")
	}
	if clip(2) != 1 || clip(-2) != -1 {
		t.Fatal("clip")
	}
}
func TestDelay(t *testing.T) {
	var d delayLine
	x := frame{1, 1}
	if d.apply(x, 2) != (frame{}) || d.apply(frame{}, 2) != (frame{}) || d.apply(frame{}, 2) != x {
		t.Fatal("delay")
	}
	if d.apply(x, 0) != x {
		t.Fatal("reset")
	}
}
func TestResample(t *testing.T) {
	for _, rates := range [][2]int{{44100, 48000}, {48000, 44100}, {48000, 48000}, {16000, 48000}} {
		var r resampler
		var q []frame
		for i := 0; i < rates[0]; i++ {
			q = r.push(q, frame{.2, .2}, rates[0], rates[1])
		}
		if math.Abs(float64(len(q)-rates[1])) > 4 {
			t.Fatalf("rate %v -> %d", rates, len(q))
		}
		for _, x := range q {
			if x != (frame{.2, .2}) {
				t.Fatal(x)
			}
		}
	}
}
