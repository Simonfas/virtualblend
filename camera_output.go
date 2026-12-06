package main

import "time"

// Consumers never replay frames from a queue. A briefly repeated frame keeps
// the consumer ticking across capture/compositor jitter, but never beyond TTL.
const cameraFrameTTL = 500 * time.Millisecond

func cameraFrameFresh(at, now time.Time) bool {
	return !at.IsZero() && !now.Before(at) && now.Sub(at) <= cameraFrameTTL
}
func skippedCameraFrames(previous, current uint64) uint64 {
	if current > previous && current-previous > 1 {
		return current - previous - 1
	}
	return 0
}
