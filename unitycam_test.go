package main

import (
	"bytes"
	"testing"
)

func TestUnityRGBA(t *testing.T) {
	src := []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}
	dst := make([]byte, 16)
	unityRGBA(dst, src, 2, 2)
	if !bytes.Equal(dst, []byte{9, 8, 7, 255, 12, 11, 10, 255, 3, 2, 1, 255, 6, 5, 4, 255}) {
		t.Fatalf("unexpected pixels: %v", dst)
	}
}
func TestUnityCameraExcluded(t *testing.T) {
	if len(parseWebcamDevices(`[dshow @ 00] "Unity Video Capture" (video)`)) != 0 {
		t.Fatal("virtual camera must not be a source")
	}
}
