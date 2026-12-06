//go:build windows

package main

var cameraDiagnosticsToggle, settingsDiagnosticsLabel uintptr
var settingsDiagnosticsLast string

func buildSettingsUI() {
	label("SETTINGS", 18, 12, 510, 22)
	child("BUTTON", "Virtual Camera", 7, 18, 48, 650, 200, 0)
	cameraDiagnosticsToggle = box("Show camera diagnostics", 32, 75, 620, 26, 310)
	check(cameraDiagnosticsToggle, cfg.ShowCameraDiagnostics)
	label("Show FPS, frame age, frames sent, requests, skipped frames and reconnects.\r\nThis setting only changes what is displayed, not the camera output.", 32, 110, 620, 46)
	label("Connection status and errors remain visible when diagnostics are disabled.", 32, 169, 620, 40)
	label("CAMERA DIAGNOSTICS", 18, 270, 650, 22)
	settingsDiagnosticsLabel = label("", 18, 300, 1120, 115)
	updateSettingsDiagnostics("Camera stopped.")
}

func updateSettingsDiagnostics(detail string) {
	if settingsDiagnosticsLabel == 0 {
		return
	}
	if !cfg.ShowCameraDiagnostics {
		detail = "Diagnostics disabled."
	}
	if detail != settingsDiagnosticsLast {
		text(settingsDiagnosticsLabel, detail)
		settingsDiagnosticsLast = detail
	}
}
