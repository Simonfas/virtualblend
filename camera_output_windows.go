//go:build windows

package main

import (
	"context"
	"fmt"
	"runtime"
	"sync/atomic"
	"time"
)

type cameraDiagnostics struct {
	status                              string
	sent, requests, reconnects, skipped uint64
	ageMS                               int64
}

var outputDiagnostics atomic.Pointer[cameraDiagnostics]

// Each consumer uses its own clock and reads the most recent completed frame.
// A slow filter, preview paint or failed handshake cannot create a send queue.
func cameraOutputWorker(ctx context.Context, done chan struct{}, sender *unitySender, frames *latestVideo, w, h, fps int) {
	defer close(done)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer sender.close()
	ticker := time.NewTicker(time.Second / time.Duration(fps))
	defer ticker.Stop()
	b := make([]byte, w*h*3)
	var seen, skipped uint64
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		seq, at, valid := frames.read(b, seen)
		skipped += skippedCameraFrames(seen, seq)
		seen = seq
		now := time.Now()
		age := int64(-1)
		if valid && !at.IsZero() {
			age = now.Sub(at).Milliseconds()
		}
		if valid && cameraFrameFresh(at, now) {
			sender.send(b, w, h)
		} else {
			sender.state = "Waiting for fresh source frame"
		}
		outputDiagnostics.Store(&cameraDiagnostics{sender.state, sender.published, sender.requests, sender.resets, skipped, age})
	}
}
func cameraPreviewWorker(ctx context.Context, done chan struct{}, frames *latestVideo, w, h int) {
	defer close(done)
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	b := make([]byte, w*h*3)
	var seen uint64
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		if !livePreviewEnabled.Load() {
			seen = 0
			continue
		}
		seq, at, valid := frames.read(b, seen)
		if !valid || !cameraFrameFresh(at, time.Now()) {
			previewFrame.Store(nil)
			seen = 0
			continue
		}
		if seq == seen {
			continue
		}
		seen = seq
		publishPreview(b, w, h)
	}
}
func (d *cameraDiagnostics) summary() string {
	age := "n/a"
	if d.ageMS >= 0 {
		age = fmt.Sprintf("%d ms", d.ageMS)
	}
	return fmt.Sprintf("%s\r\nSent: %d | Requests: %d | Reconnects: %d\r\nSkipped: %d | Output frame age: %s", d.status, d.sent, d.requests, d.reconnects, d.skipped, age)
}
