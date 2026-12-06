package main

import "math"

const noiseFrame = 480
const noiseRate = 48000
const maxMicVolume = 1000

func maxChannelVolume(i int) int {
	if i == 0 {
		return maxMicVolume
	}
	return 200
}

// RNNoise consumes 10 ms mono frames at 48 kHz, in PCM16 amplitude units.
// This adapter is independent of the Windows microphone and cable sample rates.
type noiseProcessor interface {
	process(*[noiseFrame]float32, *[noiseFrame]float32)
	close()
}
type noiseFilter struct {
	processor     noiseProcessor
	to48, from48  resampler
	input, output [noiseFrame]float32
	scratch       []frame
	used          int
}

func (f *noiseFilter) push(q []frame, x frame, inRate, outRate int) []frame {
	f.scratch = f.to48.push(f.scratch[:0], x, inRate, noiseRate)
	for _, s := range f.scratch {
		f.input[f.used] = clip((s.L+s.R)*0.5) * 32768
		f.used++
		if f.used == noiseFrame {
			f.processor.process(&f.output, &f.input)
			for _, v := range f.output {
				v = clip(v / 32768)
				q = f.from48.push(q, frame{v, v}, noiseRate, outRate)
			}
			f.used = 0
		}
	}
	return q
}
func (f *noiseFilter) close() { f.processor.close() }

// Mic-only linked peak limiter: instant attack, ~80ms gain recovery.
// Reduces overload from large digital boosts without changing desktop gain.
type peakLimiter struct {
	gain    float32
	rate    int
	release float32
}

func (l *peakLimiter) apply(x frame, rate int) frame {
	if l.rate != rate || l.gain <= 0 {
		l.rate = rate
		l.gain = 1
		l.release = float32(1 - math.Exp(-1/(.080*float64(max(1, rate)))))
	}
	x.L = sanitize(x.L)
	x.R = sanitize(x.R)
	p := max(abs(x.L), abs(x.R))
	desired := float32(1)
	if p > .98 {
		desired = .98 / p
	}
	if desired < l.gain {
		l.gain = desired
	} else {
		l.gain += (desired - l.gain) * l.release
	}
	return frame{x.L * l.gain, x.R * l.gain}
}
