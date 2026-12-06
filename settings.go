package main

const cameraRunningStatus = "Camera running."

// Diagnostic visibility changes presentation only, never capture or transport.
func cameraStatusText(showDiagnostics bool, basic, detail string) string {
	if showDiagnostics {
		return detail
	}
	return basic
}
