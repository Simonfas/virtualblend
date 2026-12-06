package main

import (
	"encoding/json"
	"math"
	"os"
	"testing"
)

type mockNoise struct {
	calls  int
	closed bool
	first  float32
}

func (m *mockNoise) process(out, in *[noiseFrame]float32) {
	m.calls++
	m.first = in[0]
	for i, v := range in {
		out[i] = v / 2
	}
}
func (m *mockNoise) close() { m.closed = true }
func TestNoiseFramesAndAmplitude(t *testing.T) {
	m := &mockNoise{}
	f := noiseFilter{processor: m}
	var q []frame
	for i := 0; i < 479; i++ {
		q = f.push(q, frame{.4, .2}, 48000, 48000)
	}
	if len(q) != 0 || m.calls != 0 {
		t.Fatal("partial frame processed")
	}
	q = f.push(q, frame{.4, .2}, 48000, 48000)
	if len(q) != 480 || m.calls != 1 || abs(m.first-9830.4) > .01 {
		t.Fatalf("frames=%d calls=%d amplitude=%f", len(q), m.calls, m.first)
	}
	for _, x := range q {
		if abs(x.L-.15) > 1e-6 || x.L != x.R {
			t.Fatal(x)
		}
	}
	f.close()
	if !m.closed {
		t.Fatal("state not closed")
	}
}
func TestNoiseSampleRates(t *testing.T) {
	for _, r := range [][2]int{{44100, 44100}, {16000, 48000}, {96000, 44100}, {48000, 96000}} {
		m := &mockNoise{}
		f := noiseFilter{processor: m}
		var q []frame
		for i := 0; i < r[0]; i++ {
			q = f.push(q, frame{.2, .2}, r[0], r[1])
		}
		if m.calls < 99 || m.calls > 100 || math.Abs(float64(len(q)-r[1])) > float64(r[1])/100+4 {
			t.Fatalf("%v: calls=%d frames=%d", r, m.calls, len(q))
		}
		for _, x := range q {
			if abs(x.L-.1) > 1e-5 || x.L != x.R {
				t.Fatal(x)
			}
		}
	}
}
func TestMicBoostAndLimiter(t *testing.T) {
	c := defaults().Channels[0]
	c.Volume = maxChannelVolume(0)
	c.NoiseReduction = true
	if maxChannelVolume(1) != 200 || c.Volume != 1000 {
		t.Fatal("wrong limits")
	}
	if x := transform(frame{.05, .05}, c); x != (frame{.5, .5}) {
		t.Fatal(x)
	}
	l := peakLimiter{}
	x := l.apply(transform(frame{.5, .25}, c), 48000)
	if x.L > .98001 || abs(x.R-x.L/2) > 1e-6 {
		t.Fatal(x)
	}
	for i := 0; i < 48000; i++ {
		x = l.apply(frame{.1, .1}, 48000)
	}
	if abs(x.L-.1) > .0001 {
		t.Fatal("release", x)
	}
	b, e := json.Marshal(c)
	if e != nil {
		t.Fatal(e)
	}
	var d Channel
	if e = json.Unmarshal(b, &d); e != nil || d != c {
		t.Fatal(d, e)
	}
}
func TestExtractRNNoisePackage(t *testing.T) {
	data, e := os.ReadFile("testdata/sample-package.tar.zst")
	if e != nil {
		t.Fatal(e)
	}
	dll, lic, e := extractRNNoise(data)
	if e != nil || string(dll) != "MZtest" || string(lic) != "test license" {
		t.Fatal(e, string(dll), string(lic))
	}
	if _, _, e = extractRNNoise([]byte("bad data")); e == nil {
		t.Fatal("accepted invalid data")
	}
}
