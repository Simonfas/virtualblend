package main

import (
	"io"
	"sync"
	"time"
)

// A one-frame mailbox: no FIFO, no unbounded buffering. The producer owns its
// back buffer until publish swaps it with the mailbox buffer. The consumer
// copies only new complete frames under the same lock.
type latestVideo struct {
	mu    sync.Mutex
	data  []byte
	seq   uint64
	at    time.Time
	valid bool
}

func newLatestVideo(size int) *latestVideo { return &latestVideo{data: make([]byte, size)} }
func (v *latestVideo) publish(back []byte, at time.Time) []byte {
	v.mu.Lock()
	defer v.mu.Unlock()
	old := v.data
	v.data = back
	v.seq++
	v.at = at
	v.valid = true
	return old
}
func (v *latestVideo) invalidate() { v.mu.Lock(); v.valid = false; v.mu.Unlock() }
func (v *latestVideo) read(dst []byte, seen uint64) (seq uint64, at time.Time, valid bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.valid && v.seq != seen {
		copy(dst, v.data)
	}
	return v.seq, v.at, v.valid
}
func drainVideo(r io.Reader, v *latestVideo, size int) error {
	back := make([]byte, size)
	for {
		if _, err := io.ReadFull(r, back); err != nil {
			return err
		}
		back = v.publish(back, time.Now())
	}
}
