//go:build windows

package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

var camSource, camSize, camFPS, camName, camRefresh, camStart, camStop, camStatus uintptr
var camCancel context.CancelFunc
var camDone chan struct{}
var camState atomic.Value
var camMetrics atomic.Value
var camLast string
var camDevicesResult = make(chan webcamScan, 1)
var camDevices []Device

type webcamScan struct {
	devices []webcamDevice
	status  string
}

var camScanning bool
var camSetupRunning bool
var camInstall, camRemove uintptr
var camSetupResult = make(chan string, 1)

func cameraSetup(remove bool) {
	if camSetupRunning || camDone != nil {
		return
	}
	if !remove && !cameraPayloadReady() {
		message("This source-only build does not include camera filters. Download the full GitHub release.")
		return
	}
	question := "Install or repair VirtualBlend Camera? Windows will ask for administrator permission. Close apps using the camera first."
	if remove {
		question = "Remove VirtualBlend Camera? Close receiving apps first. Your audio settings will not be changed."
	}
	r, _, _ := msgBox.Call(window, pstr(question), pstr("VirtualBlend"), 0x34)
	if r != 6 {
		return
	}
	camSetupRunning = true
	cameraButtons(false)
	camState.Store("Waiting for camera setup...")
	go func() {
		if err := cameraElevated(remove); err != nil {
			camSetupResult <- err.Error()
			return
		}
		if remove {
			camSetupResult <- "VirtualBlend Camera removed."
		} else {
			camSetupResult <- "VirtualBlend Camera installed. Restart receiving apps to refresh their camera list."
		}
	}()
}

func exeFolder() string { p, _ := os.Executable(); return filepath.Dir(p) }
func ffmpegPath() (string, error) {
	p := filepath.Join(exeFolder(), "ffmpeg.exe")
	if s, e := os.Stat(p); e == nil && !s.IsDir() {
		return p, nil
	}
	return exec.LookPath("ffmpeg.exe")
}
func cameraOptions(h uintptr, choices ...string) {
	for _, s := range choices {
		send.Call(h, cbAdd, 0, pstr(s))
	}
	sm(h, cbSet, 0, 0)
}
func refreshWebcams() {
	if camScanning || camDone != nil || camSetupRunning {
		return
	}
	camScanning = true
	en(camRefresh, false)
	en(camName, false)
	camState.Store("Searching for webcam devices...")
	go func() {
		p, e := ffmpegPath()
		if e != nil {
			camDevicesResult <- webcamScan{status: "FFmpeg not found. Put ffmpeg.exe next to VirtualBlend.exe or on PATH, then click Refresh webcams."}
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		c := exec.CommandContext(ctx, p, "-hide_banner", "-list_devices", "true", "-f", "dshow", "-i", "dummy")
		c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		b, err := c.CombinedOutput()
		if ctx.Err() != nil {
			camDevicesResult <- webcamScan{status: "Webcam scan timed out. Click Refresh webcams to retry."}
			return
		}
		devices := parseWebcamDevices(string(b))
		if len(devices) == 0 {
			status := "No webcam devices found. Check FFmpeg and Windows camera permissions."
			if len(b) == 0 && err != nil {
				status = "Could not run FFmpeg: " + err.Error()
			}
			camDevicesResult <- webcamScan{status: status}
			return
		}
		camDevicesResult <- webcamScan{devices: devices, status: fmt.Sprintf("%d webcam device(s) found. Select a webcam for physical webcam mode.", len(devices))}
	}()
}
func cameraUI() {
	label("VIRTUAL CAMERA", 18, 12, 510, 22)
	label("Video source", 18, 44, 510, 20)
	camSource = combo(18, 66, 510, 201)
	cameraOptions(camSource, "Animated test pattern", "Primary desktop (visible screen)", "Physical webcam (FFmpeg)", "Window Capture")
	label("Webcam device (physical webcam mode only)", 18, 101, 510, 20)
	camName = combo(18, 123, 510, 202)
	camRefresh = button("Refresh webcams", 18, 155, 250, 28, 203)
	button("Get FFmpeg", 278, 155, 250, 28, 204)
	label("Resolution", 18, 196, 250, 20)
	label("Frame rate", 278, 196, 250, 20)
	camSize = combo(18, 218, 250, 205)
	cameraOptions(camSize, "1280 x 720", "1920 x 1080", "640 x 480")
	camFPS = combo(278, 218, 250, 206)
	cameraOptions(camFPS, "30 FPS", "15 FPS", "60 FPS")
	camStart = button("Start virtual camera", 18, 263, 250, 34, 207)
	camStop = button("Stop virtual camera", 278, 263, 250, 34, 208)
	camInstall = button("Install / repair camera", 18, 309, 250, 30, 209)
	camRemove = button("Uninstall camera", 278, 309, 250, 30, 210)
	camStatus = label("Stopped. Install VirtualBlend Camera once, then select it in your receiving app.", 18, 355, 510, 68)

	buildAdvancedVideoUI()
	buildSceneUI()
	en(camStop, false)
	// Scan when the camera tab is first selected.
}
func cameraCommand(id int) {
	switch id {
	case 203:
		refreshWebcams()
	case 204:
		_ = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", "https://ffmpeg.org/download.html").Start()
	case 209:
		cameraSetup(false)
	case 210:
		cameraSetup(true)
	case 212:
		refreshWindows()
	case 213:
		livePreviewEnabled.Store(checked(previewToggle))
		if !livePreviewEnabled.Load() {
			previewFrame.Store(nil)
		}
		user.NewProc("InvalidateRect").Call(previewHWND, 0, 0)
	case 207:
		if camDone != nil || camSetupRunning {
			return
		}
		if !cameraInstalled() {
			message("Install VirtualBlend Camera first using Install / repair camera.")
			return
		}
		src := int(sm(camSource, cbGet, 0, 0))
		sizes := [][2]int{{1280, 720}, {1920, 1080}, {640, 480}}
		rates := []int{30, 15, 60}
		si, fi := int(sm(camSize, cbGet, 0, 0)), int(sm(camFPS, cbGet, 0, 0))
		if si < 0 || si >= len(sizes) || fi < 0 || fi >= len(rates) {
			return
		}
		name := selectID(camName, camDevices)
		if src == 2 && (camScanning || name == "") {
			message("Select a webcam from the dropdown. If the list is empty, install FFmpeg and click Refresh webcams.")
			return
		}
		var target captureWindow
		if src == 3 {
			var ok bool
			target, ok = selectedWindow()
			if !ok {
				message("Select a window after clicking Refresh windows.")
				return
			}
		}
		if src == 1 {
			r, _, _ := msgBox.Call(window, pstr("This will share everything visible on your primary screen with apps using the virtual camera. Continue?"), pstr("VirtualBlend"), 0x34)
			if r != 6 {
				return
			}
		}
		ctx, cancel := context.WithCancel(context.Background())
		camCancel = cancel
		camDone = make(chan struct{})
		outputDiagnostics.Store(nil)
		camMetrics.Store("")
		camState.Store("Starting camera...")
		go cameraRun(ctx, camDone, src, name, sizes[si][0], sizes[si][1], rates[fi], target)
		cameraButtons(true)
	case 208:
		if camCancel != nil {
			camCancel()
			camState.Store("Stopping camera...")
			en(camStop, false)
		}
	}
}

func updateCameraUI() {
	updatePreview()
	select {
	case result := <-camSetupResult:
		camSetupRunning = false
		cameraButtons(false)
		camState.Store(result)
	default:
	}
	select {
	case result := <-camDevicesResult:
		camScanning = false
		previous := selectID(camName, camDevices)
		camDevices = nil
		for _, d := range result.devices {
			camDevices = append(camDevices, Device{ID: d.ID, Name: d.Name})
		}
		fill(camName, camDevices, previous)
		if previous != "" && pick(camDevices, previous) == "" {
			sm(camName, cbSet, ^uintptr(0), 0)
		}
		if camDone == nil && !camSetupRunning {
			camState.Store(result.status)
			en(camRefresh, true)
			en(camName, len(camDevices) > 0)
		}
	default:
	}
	if camDone != nil {
		select {
		case <-camDone:
			camDone = nil
			camCancel = nil
			previewFrame.Store(nil)
			cameraButtons(false)
		default:
		}
	}
	if v := camState.Load(); v != nil {
		state := v.(string)
		basic, detail := state, state
		if camDone != nil && state == cameraRunningStatus {
			if d := outputDiagnostics.Load(); d != nil {
				basic += "\r\n" + d.status
			}
			if m := camMetrics.Load(); m != nil && m.(string) != "" {
				detail = m.(string)
			}
			if d := outputDiagnostics.Load(); d != nil {
				detail += "\r\n" + d.summary()
			}
		}
		shown := cameraStatusText(cfg.ShowCameraDiagnostics, basic, detail)
		if shown != camLast {
			text(camStatus, shown)
			camLast = shown
		}
		updateSettingsDiagnostics(detail)
	}
}
func cameraButtons(running bool) {
	en(camInstall, !running && !camSetupRunning)
	en(camRemove, !running && !camSetupRunning)
	for _, h := range []uintptr{camSource, camSize, camFPS, camStart} {
		en(h, !running && !camSetupRunning)
	}
	en(camName, !running && !camSetupRunning && !camScanning && len(camDevices) > 0)
	en(camRefresh, !running && !camSetupRunning && !camScanning)
	en(camStop, running)
}
func cameraRun(ctx context.Context, done chan struct{}, source int, name string, w, h, fps int, target captureWindow) {
	defer close(done)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	sender, err := newUnitySender(w, h)
	if err != nil {
		camState.Store(err.Error())
		return
	}
	processed := newLatestVideo(w * h * 3)
	workerCtx, stopWorkers := context.WithCancel(ctx)
	outputDone, previewDone := make(chan struct{}), make(chan struct{})
	go cameraOutputWorker(workerCtx, outputDone, sender, processed, w, h, fps)
	go cameraPreviewWorker(workerCtx, previewDone, processed, w, h)
	defer func() { stopWorkers(); <-outputDone; <-previewDone }()
	b := make([]byte, w*h*3)
	processedBack := make([]byte, len(b))
	var next func(int) error
	var webcam *latestVideo
	var webcamErr chan error
	var webcamSeq uint64
	var webcamAt time.Time
	switch source {
	case 0:
		next = func(n int) error { cameraPattern(b, w, h, n*8); return nil }
	case 1:
		capture, cleanup, err := newScreenCapture(w, h, b)
		if err != nil {
			camState.Store(err.Error())
			return
		}
		defer cleanup()
		next = func(_ int) error { return capture() }
	case 2:
		p, err := ffmpegPath()
		if err != nil {
			camState.Store("FFmpeg not found. Put ffmpeg.exe next to VirtualBlend.exe or on PATH.")
			return
		}
		c := exec.CommandContext(ctx, p, "-nostdin", "-hide_banner", "-loglevel", "error", "-f", "dshow", "-rtbufsize", "16M", "-i", "video="+name, "-an", "-vf", webcamFillFilter(w, h, fps), "-pix_fmt", "bgr24", "-f", "rawvideo", "pipe:1")
		c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		stdout, err := c.StdoutPipe()
		if err != nil {
			camState.Store(err.Error())
			return
		}
		if err = c.Start(); err != nil {
			camState.Store(err.Error())
			return
		}
		defer func() { _ = c.Process.Kill(); _ = stdout.Close(); _ = c.Wait() }()
		webcam = newLatestVideo(len(b))
		webcamErr = make(chan error, 1)
		go func() { webcamErr <- drainVideo(stdout, webcam, len(b)) }()
	case 3:
		capture, cleanup, err := newWindowCapture(target, w, h, b)
		if err != nil {
			camState.Store(err.Error())
			return
		}
		defer cleanup()
		next = func(_ int) error { return capture() }
	default:
		camState.Store("Unknown source.")
		return
	}
	ticker := time.NewTicker(time.Second / time.Duration(fps))
	defer ticker.Stop()
	last := time.Now()
	started := last
	frames := 0
	var current *[]compiledFilter
	pipe := newVideoPipeline(nil, fps)
	scene := &sceneRenderer{ctx: ctx}
	defer scene.close()
	var dropped uint64
	var processedAge time.Duration
	for {
		n := int(time.Since(started) * time.Duration(fps) / time.Second)
		select {
		case <-ctx.Done():
			camState.Store("Stopped.")
			return
		default:
		}
		if webcam != nil {
			// Always drain FFmpeg on its own goroutine; render only the latest
			// complete frame at the selected output rate. Never process a FIFO.
			select {
			case <-ctx.Done():
				camState.Store("Stopped.")
				return
			case err := <-webcamErr:
				if ctx.Err() != nil {
					camState.Store("Stopped.")
				} else {
					camState.Store("Webcam stream ended: " + err.Error())
				}
				return
			case <-ticker.C:
			}
			seq, at, ok := webcam.read(b, webcamSeq)
			if !ok || seq == webcamSeq {
				if time.Since(last) > time.Second && (webcamAt.IsZero() || time.Since(webcamAt) > time.Second) {
					camState.Store("Waiting for a fresh webcam frame...")
				}
				continue
			}
			if seq > webcamSeq+1 {
				dropped += seq - webcamSeq - 1
			}
			webcamSeq, webcamAt = seq, at
		} else if err := next(n); err != nil {
			if ctx.Err() != nil {
				camState.Store("Stopped.")
			} else {
				camState.Store("Video source failed: " + err.Error() + ". Check camera name, permissions and whether another app is using it.")
			}
			return
		}
		if snap := filterSnapshot.Load(); snap != current {
			current = snap
			if snap != nil {
				pipe = newVideoPipeline(*snap, fps)
			}
		}
		pipe.apply(b, w, h, n)
		failures := scene.draw(b, w, h, fps, n)
		copy(processedBack, b)
		processedBack = processed.publish(processedBack, time.Now())
		if webcam != nil {
			processedAge = time.Since(webcamAt)
		}
		frames++
		if elapsed := time.Since(last); elapsed > time.Second {
			status := ""
			if failures > 0 {
				status += fmt.Sprintf("; %d layer(s) unavailable", failures)
			}
			if webcam != nil {
				status += fmt.Sprintf("; webcam skips %d / %d ms", dropped, processedAge.Milliseconds())
			}
			camMetrics.Store(fmt.Sprintf("%dx%d / %.1f FPS (target %d)%s", w, h, float64(frames)/elapsed.Seconds(), fps, status))
			camState.Store(cameraRunningStatus)
			last = time.Now()
			frames = 0
			dropped = 0
		}
		if source != 2 {
			select {
			case <-ctx.Done():
				camState.Store("Stopped.")
				return
			case <-ticker.C:
			}
		}
	}
}

// Primary-display capture using a top-down 32-bit DIB; letterbox instead of distorting.
func newScreenCapture(w, h int, out []byte) (func() error, func(), error) {
	dc, _, _ := user.NewProc("GetDC").Call(0)
	if dc == 0 {
		return nil, nil, fmt.Errorf("GetDC failed")
	}
	release := func() { user.NewProc("ReleaseDC").Call(0, dc) }
	mem, _, _ := gdi.NewProc("CreateCompatibleDC").Call(dc)
	if mem == 0 {
		release()
		return nil, nil, fmt.Errorf("CreateCompatibleDC failed")
	}
	delDC := func() { gdi.NewProc("DeleteDC").Call(mem); release() }
	info := [10]uint32{40, uint32(w), uint32(int32(-h)), 0x00200001, 0, 0, 0, 0, 0, 0}
	var bits uintptr
	bm, _, _ := gdi.NewProc("CreateDIBSection").Call(dc, uintptr(unsafe.Pointer(&info[0])), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bm == 0 || bits == 0 {
		delDC()
		return nil, nil, fmt.Errorf("CreateDIBSection failed")
	}
	old, _, _ := gdi.NewProc("SelectObject").Call(mem, bm)
	if old == 0 || old == ^uintptr(0) {
		gdi.NewProc("DeleteObject").Call(bm)
		delDC()
		return nil, nil, fmt.Errorf("SelectObject failed")
	}
	clean := func() { gdi.NewProc("SelectObject").Call(mem, old); gdi.NewProc("DeleteObject").Call(bm); delDC() }
	metrics := user.NewProc("GetSystemMetrics")
	stretch := gdi.NewProc("StretchBlt")
	black := gdi.NewProc("PatBlt")
	gdi.NewProc("SetStretchBltMode").Call(mem, 4)
	return func() error {
		sw, _, _ := metrics.Call(0)
		sh, _, _ := metrics.Call(1)
		if sw == 0 || sh == 0 {
			return fmt.Errorf("display unavailable")
		}
		dw, dh := w, h
		if int(sw)*h > int(sh)*w {
			dh = int(sh) * w / int(sw)
		} else {
			dw = int(sw) * h / int(sh)
		}
		black.Call(mem, 0, 0, uintptr(w), uintptr(h), 0x42)
		r, _, _ := stretch.Call(mem, uintptr((w-dw)/2), uintptr((h-dh)/2), uintptr(dw), uintptr(dh), dc, 0, 0, sw, sh, 0x40cc0020)
		if r == 0 {
			return fmt.Errorf("screen capture failed")
		}
		pixels := unsafe.Slice((*byte)(unsafe.Pointer(bits)), w*h*4)
		for i, j := 0, 0; i < len(out); i, j = i+3, j+4 {
			out[i], out[i+1], out[i+2] = pixels[j], pixels[j+1], pixels[j+2]
		}
		return nil
	}, clean, nil
}
