package main

import "strings"

// The adapter name remains unchanged when the recording endpoint is renamed.
func isVBCable(name, adapter string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	a := strings.ToLower(strings.TrimSpace(adapter))
	return strings.Contains(a, "vb-audio virtual cable") || strings.Contains(n, "vb-audio virtual cable") || n == "cable input" || n == "cable output" || n == "cable in 16ch"
}
