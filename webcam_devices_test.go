package main

import "testing"

func TestWebcamDevices(t *testing.T) {
	input := `[dshow @ 00] "USB Camera" (video)
[dshow @ 00]   Alternative name "@device_pnp_A"
[dshow @ 00] "Microphone" (audio)
[dshow @ 00]   Alternative name "@device_audio"
[dshow @ 00] "DirectShow Softcam" (video)
[dshow @ 00]   Alternative name "@device_softcam"
[dshow @ 00] "VirtualBlend Camera" (video)
[dshow @ 00]   Alternative name "@device_virtualblend"
[dshow @ 00] "USB Camera" (video)
[dshow @ 00]   Alternative name "@device_pnp_B"
[dshow @ 00] "Integrated Webcam" (video)
Error opening input file dummy.`
	got := parseWebcamDevices(input)
	want := []webcamDevice{{"USB Camera (1)", "@device_pnp_A"}, {"USB Camera (2)", "@device_pnp_B"}, {"Integrated Webcam", "Integrated Webcam"}}
	if len(got) != len(want) {
		t.Fatalf("got %#v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("got %#v want %#v", got[i], want[i])
		}
	}
}
func TestWebcamDevicesEmpty(t *testing.T) {
	if got := parseWebcamDevices(`[dshow @ 00] "DirectShow Softcam" (video)`); len(got) != 0 {
		t.Fatal(got)
	}
}
