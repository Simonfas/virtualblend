package main

import (
	"fmt"
	"strings"
)

type webcamDevice struct{ Name, ID string }

// FFmpeg writes DirectShow's device list to stderr and exits nonzero even on success.
// Keep alternative names as stable identifiers so identical friendly names can be selected.
func parseWebcamDevices(output string) []webcamDevice {
	var devices []webcamDevice
	last := -1
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "[dshow @") {
			continue
		}
		a, z := strings.Index(line, "\""), strings.LastIndex(line, "\"")
		if a < 0 || z <= a {
			last = -1
			continue
		}
		name := line[a+1 : z]
		if strings.HasSuffix(line, "(video)") {
			last = -1
			if name == "" || (strings.Contains(strings.ToLower(name), "softcam") || strings.Contains(strings.ToLower(name), "unity video capture") || strings.Contains(strings.ToLower(name), "virtualblend camera")) {
				continue
			}
			devices = append(devices, webcamDevice{Name: name, ID: name})
			last = len(devices) - 1
		} else if strings.Contains(line[:a], "Alternative name") && last >= 0 {
			if name != "" {
				devices[last].ID = name
			}
			last = -1
		} else {
			last = -1
		}
	}
	counts := map[string]int{}
	for _, d := range devices {
		counts[d.Name]++
	}
	seen := map[string]int{}
	for i := range devices {
		n := devices[i].Name
		if counts[n] > 1 {
			seen[n]++
			devices[i].Name = fmt.Sprintf("%s (%d)", n, seen[n])
		}
	}
	return devices
}
