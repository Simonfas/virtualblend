package main

import (
	"bytes"
	"testing"
	"time"
)

func TestCameraFrameFreshness(t *testing.T) {
	now := time.Now()
	for _, tc := range []struct {
		at   time.Time
		want bool
	}{{time.Time{}, false}, {now, true}, {now.Add(-500 * time.Millisecond), true}, {now.Add(-501 * time.Millisecond), false}, {now.Add(time.Second), false}} {
		if cameraFrameFresh(tc.at, now) != tc.want {
			t.Fatal(tc)
		}
	}
}
func TestCameraIndependentReaders(t *testing.T) {
	m := newLatestVideo(3)
	b := []byte{1, 2, 3}
	b = m.publish(b, time.Now())
	out, preview := make([]byte, 3), make([]byte, 3)
	s, _, _ := m.read(out, 0)
	copy(b, []byte{4, 5, 6})
	b = m.publish(b, time.Now())
	copy(b, []byte{7, 8, 9})
	m.publish(b, time.Now())
	p, _, _ := m.read(preview, 0)
	if s != 1 || p != 3 || !bytes.Equal(out, []byte{1, 2, 3}) || !bytes.Equal(preview, []byte{7, 8, 9}) {
		t.Fatal(s, p, out, preview)
	}
	n, _, _ := m.read(out, s)
	if n != 3 || skippedCameraFrames(s, n) != 1 || !bytes.Equal(out, preview) {
		t.Fatal(n, out, preview)
	}
}
func TestCameraSkippedFrames(t *testing.T) {
	for _, tc := range []struct{ a, b, w uint64 }{{0, 1, 0}, {1, 1, 0}, {10, 2, 0}, {1, 100, 98}, {0, 10, 9}} {
		if skippedCameraFrames(tc.a, tc.b) != tc.w {
			t.Fatal(tc)
		}
	}
}
