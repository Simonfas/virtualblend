package main

import "testing"

func TestVBCableDetection(t *testing.T) {
	for _, c := range []struct {
		name, adapter string
		want          bool
	}{
		{"CABLE Input (VB-Audio Virtual Cable)", "", true},
		{"CABLE Output (VB-Audio Virtual Cable)", "", true},
		{"Output", "VB-Audio Virtual Cable", true},
		{"CABLE In 16ch", "", true},
		{"CABLE Output", "", true},
		{"Output (Virtual Audio Driver)", "Virtual Audio Driver", false},
		{"Microphone", "USB Audio Device", false},
		{"Speakers", "Realtek Audio", false},
		{"Output", "", false},
	} {
		if got := isVBCable(c.name, c.adapter); got != c.want {
			t.Errorf("%q / %q: got %t, want %t", c.name, c.adapter, got, c.want)
		}
	}
}
