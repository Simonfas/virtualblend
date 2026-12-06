package main

import (
	"encoding/json"
	"testing"
)

func TestCameraDiagnosticsDefaultAndMigration(t *testing.T) {
	if defaults().ShowCameraDiagnostics {
		t.Fatal("diagnostics must default to off")
	}
	var old Config
	if err := json.Unmarshal([]byte(`{"Mode":1}`), &old); err != nil {
		t.Fatal(err)
	}
	if old.ShowCameraDiagnostics {
		t.Fatal("legacy settings must default to off")
	}
	old.ShowCameraDiagnostics = true
	b, err := json.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	var restored Config
	if err := json.Unmarshal(b, &restored); err != nil {
		t.Fatal(err)
	}
	if !restored.ShowCameraDiagnostics {
		t.Fatal("setting not preserved")
	}
}
func TestCameraStatusVisibility(t *testing.T) {
	basic := "Camera running.\r\nReceiver requesting frames"
	details := "FPS: 30\r\nSent: 297"
	if cameraStatusText(false, basic, details) != basic {
		t.Fatal("diagnostics visible by default")
	}
	if cameraStatusText(true, basic, details) != details {
		t.Fatal("diagnostics missing")
	}
	if cameraStatusText(false, "Webcam failed", "Webcam failed") != "Webcam failed" {
		t.Fatal("error hidden")
	}
}
