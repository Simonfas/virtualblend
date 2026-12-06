//go:build windows

package main

import (
	"fmt"
	"math"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"
)

const testRate = 48000
const testFrames = 5 * testRate

type OutputTest struct {
	busy      atomic.Bool
	level     atomic.Uint32
	message   atomic.Value
	mu        sync.Mutex
	recording []frame
	stop      chan struct{}
	done      chan struct{}
}

func (t *OutputTest) hasRecording() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return len(t.recording) > 0
}
func (t *OutputTest) status(s string) { t.message.Store(s) }
func (t *OutputTest) peak(v float32)  { t.level.Store(math.Float32bits(v)) }
func (t *OutputTest) cancel() {
	if t.busy.Load() && t.stop != nil {
		select {
		case <-t.stop:
		default:
			close(t.stop)
		}
	}
}

// Start/cancel are called only from the window thread.
func (t *OutputTest) launch(work func(chan struct{}) error) {
	if !t.busy.CompareAndSwap(false, true) {
		return
	}
	t.stop = make(chan struct{})
	t.done = make(chan struct{})
	stop, done := t.stop, t.done
	go func() {
		defer close(done)
		defer t.busy.Store(false)
		defer t.peak(0)
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		r, _, _ := coInit.Call(0, 0)
		if err := hr(r, "Initialize COM"); err != nil {
			t.status(err.Error())
			return
		}
		defer coUninit.Call()
		if err := work(stop); err != nil {
			t.status("Test error: " + err.Error())
		}
	}()
}
func (t *OutputTest) record(id string) {
	if t.busy.Load() {
		return
	}
	t.mu.Lock()
	t.recording = nil
	t.mu.Unlock()
	t.status("Opening virtual microphone…")
	t.launch(func(stop chan struct{}) error {
		e, err := enumerator()
		if err != nil {
			return err
		}
		defer release(e)
		s, err := openStream(e, id, true, false)
		if err != nil {
			return err
		}
		defer s.close()
		if err = s.start(); err != nil {
			return err
		}
		samples := make([]frame, 0, testFrames+2048)
		var res resampler
		tick := time.NewTicker(5 * time.Millisecond)
		defer tick.Stop()
		deadline := time.Now().Add(8 * time.Second)
		var peak float32
		for len(samples) < testFrames {
			select {
			case <-stop:
				t.status("Test cancelled.")
				return nil
			case <-tick.C:
			}
			if time.Now().After(deadline) {
				return fmt.Errorf("capture did not return five seconds of audio; check the driver and privacy settings")
			}
			var current float32
			for j := 0; j < 128 && len(samples) < testFrames; j++ {
				var next uint32
				if err = hr(method(s.service, 5, uintptr(unsafe.Pointer(&next))), "Read capture packet size"); err != nil {
					return err
				}
				if next == 0 {
					break
				}
				var p uintptr
				var n, flags uint32
				if err = hr(method(s.service, 3, uintptr(unsafe.Pointer(&p)), uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&flags)), 0, 0), "Read virtual microphone"); err != nil {
					return err
				}
				var b []byte
				if flags&2 == 0 && p != 0 {
					b = unsafe.Slice((*byte)(unsafe.Pointer(p)), int(n)*s.f.align)
				}
				for i := 0; i < int(n) && len(samples) < testFrames; i++ {
					var x frame
					if len(b) > 0 {
						off := i * s.f.align
						x.L = s.f.decode(b[off:])
						x.R = x.L
						if s.f.channels > 1 {
							x.R = s.f.decode(b[off+s.f.bits/8:])
						}
					}
					current = max(current, abs(x.L), abs(x.R))
					samples = res.push(samples, x, s.f.rate, testRate)
				}
				if err = hr(method(s.service, 4, uintptr(n)), "Release capture packet"); err != nil {
					return err
				}
			}
			peak = max(peak, current)
			t.peak(current)
			t.status(fmt.Sprintf("Recording Output: %.1f / 5.0 s", float64(len(samples))/testRate))
		}
		t.mu.Lock()
		t.recording = samples[:testFrames]
		t.mu.Unlock()
		if peak < 0.0001 {
			t.status("Recorded 5 seconds — silence detected. Check the driver/routing. Stop mixer to play.")
		} else {
			t.status(fmt.Sprintf("Recorded 5 seconds — peak %.1f dBFS. Stop mixer to play.", 20*math.Log10(float64(peak))))
		}
		return nil
	})
}
func (t *OutputTest) play(id string) {
	if t.busy.Load() {
		return
	}
	t.mu.Lock()
	samples := t.recording
	t.mu.Unlock()
	if len(samples) == 0 {
		return
	}
	t.status("Opening playback device…")
	t.launch(func(stop chan struct{}) error {
		e, err := enumerator()
		if err != nil {
			return err
		}
		defer release(e)
		s, err := openStream(e, id, false, false)
		if err != nil {
			return err
		}
		defer s.close()
		var res resampler
		out := make([]frame, 0, len(samples)*s.f.rate/testRate+2)
		for _, x := range samples {
			out = res.push(out, x, testRate, s.f.rate)
		}
		if err = s.start(); err != nil {
			return err
		}
		tick := time.NewTicker(5 * time.Millisecond)
		defer tick.Stop()
		deadline := time.Now().Add(12 * time.Second)
		pos := 0
		for {
			select {
			case <-stop:
				t.status("Playback cancelled.")
				return nil
			case <-tick.C:
			}
			if time.Now().After(deadline) {
				return fmt.Errorf("playback timed out")
			}
			var padding uint32
			if err = hr(method(s.client, 6, uintptr(unsafe.Pointer(&padding))), "Read playback buffer"); err != nil {
				return err
			}
			if pos == len(out) {
				if padding == 0 {
					t.status("Playback finished. Recording is kept in memory until the next test or exit.")
					return nil
				}
				continue
			}
			n := min(int(s.capacity)-int(padding), len(out)-pos)
			if n <= 0 {
				continue
			}
			var p uintptr
			if err = hr(method(s.service, 3, uintptr(n), uintptr(unsafe.Pointer(&p))), "Get playback buffer"); err != nil {
				return err
			}
			b := unsafe.Slice((*byte)(unsafe.Pointer(p)), n*s.f.align)
			clear(b)
			var peak float32
			for i, x := range out[pos : pos+n] {
				off := i * s.f.align
				peak = max(peak, abs(x.L), abs(x.R))
				if s.f.channels == 1 {
					s.f.encode(b[off:], (x.L+x.R)/2)
				} else {
					s.f.encode(b[off:], x.L)
					s.f.encode(b[off+s.f.bits/8:], x.R)
				}
			}
			if err = hr(method(s.service, 4, uintptr(n), 0), "Send playback"); err != nil {
				return err
			}
			pos += n
			t.peak(peak)
			t.status(fmt.Sprintf("Playing test recording: %.1f / 5.0 s", float64(pos)/float64(s.f.rate)))
		}
	})
}
