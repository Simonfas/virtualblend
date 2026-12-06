package main

import (
	"os"
	"testing"
)

func TestCameraPayload(t *testing.T) {
	// The source-only tree must never report missing or invalid native filters as ready.
	_, e := os.Stat("camera_payload/VirtualBlendCamera64.dll")
	if os.IsNotExist(e) {
		if cameraPayloadReady() {
			t.Fatal("source-only build claims to include camera")
		}
		return
	}
	if !cameraPayloadReady() {
		t.Fatal("native camera payload invalid or incomplete")
	}
	for _, bits := range []int{32, 64} {
		if b, e := cameraBinary(bits); e != nil || len(b) == 0 {
			t.Fatalf("%d-bit filter: %v", bits, e)
		}
	}
}
