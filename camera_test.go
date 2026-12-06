package main

import "testing"

func TestCameraPattern(t *testing.T) {
	b := make([]byte, 32*16*3)
	cameraPattern(b, 32, 16, 0)
	if b[0] != 255 || b[1] != 255 || b[2] != 255 {
		t.Fatal("white bar")
	}
	i := 4 * 3
	if b[i] != 0 || b[i+1] != 255 || b[i+2] != 255 {
		t.Fatal("expected BGR yellow")
	}
	i = 12 * 32 * 3
	if b[i] != 255 {
		t.Fatal("missing motion marker")
	}
	cameraPattern(b, 32, 16, 12)
	if b[i] != 24 {
		t.Fatal("marker did not move")
	}
}
