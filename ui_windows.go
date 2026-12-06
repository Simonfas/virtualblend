//go:build windows

package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"syscall"
	"time"
	"unsafe"
)

var user = syscall.NewLazyDLL("user32.dll")
var kernel = syscall.NewLazyDLL("kernel32.dll")
var gdi = syscall.NewLazyDLL("gdi32.dll")
var common = syscall.NewLazyDLL("comctl32.dll")
var createWindow = user.NewProc("CreateWindowExW")
var send = user.NewProc("SendMessageW")
var defWindow = user.NewProc("DefWindowProcW")
var setText = user.NewProc("SetWindowTextW")
var getText = user.NewProc("GetWindowTextW")
var enableWindow = user.NewProc("EnableWindow")
var msgBox = user.NewProc("MessageBoxW")
var window uintptr
var mainTabs uintptr
var pageControls [3][]uintptr
var buildingPage = -1
var activePage int
var cameraPageOpened bool

// Keep all pages alive: switching tabs only changes control visibility.
// This preserves mixer state, camera streaming and device selections.
type tabItem struct {
	Mask, State, StateMask uint32
	Text                   *uint16
	TextMax, Image         int32
	Param                  uintptr
}
type notifyHeader struct {
	From, ID uintptr
	Code     int32
}

func buildMainTabs() {
	mainTabs = child("SysTabControl32", "", 0x10000, 12, 8, 1184, 28, 300)
	for i, caption := range []string{"Audio Mixer", "Virtual Camera", "Settings"} {
		item := tabItem{Mask: 1, Text: utf(caption), Image: -1}
		sm(mainTabs, 0x133e, uintptr(i), uintptr(unsafe.Pointer(&item)))
		runtime.KeepAlive(item.Text)
	}
}
func showMainPage(page int) {
	if page < 0 || page >= len(pageControls) {
		return
	}
	sm(mainTabs, 0x130c, uintptr(page), 0)
	user.NewProc("SetFocus").Call(mainTabs)
	for i, controls := range pageControls {
		var cmd uintptr
		if i == page {
			cmd = 5
		}
		for _, h := range controls {
			user.NewProc("ShowWindow").Call(h, cmd)
		}
	}
	activePage = page
	if page == 1 && !cameraPageOpened {
		cameraPageOpened = true
		refreshWebcams()
		refreshWindows()
	}
}

var font uintptr
var instance uintptr
var engine Engine
var cfg Config
var micDevices, desktopDevices, outputDevices []Device
var micCombo, desktopCombo, outCombo, startBtn, stopBtn, refreshBtn, statusLabel, outputMeter uintptr
var controls [2]channelUI
var testDevices []Device
var testCombo, testRecord, testPlay, testCancel, testMeter, testLabel uintptr
var tester OutputTest
var lastTestStatus string
var lastStatus string
var lastState int32 = -1
var configPath string
var loading bool
var noiseCheck, noiseInstall, noiseLabel uintptr
var noiseAvailable, noiseInstalling bool
var noiseInstallDone = make(chan error, 1)

const (
	wmCommand = 0x111
	wmTimer   = 0x113
	wmHScroll = 0x114
	wmClose   = 0x10
	wmDestroy = 2
	cbAdd     = 0x143
	cbReset   = 0x14b
	cbGet     = 0x147
	cbSet     = 0x14e
	bmGet     = 0xf0
	bmSet     = 0xf1
	tbGet     = 0x400
	tbSet     = 0x405
	tbRange   = 0x406
	pbSet     = 0x402
	pbRange   = 0x406
)

type channelUI struct{ enabled, mute, mono, locked, volume, balance, delay, volumeLabel, balanceLabel, meter uintptr }

func pstr(s string) uintptr    { return uintptr(unsafe.Pointer(utf(s))) }
func text(h uintptr, s string) { setText.Call(h, uintptr(unsafe.Pointer(utf(s)))) }
func get(h uintptr) string {
	var b [64]uint16
	getText.Call(h, uintptr(unsafe.Pointer(&b[0])), 64)
	return syscall.UTF16ToString(b[:])
}
func message(s string) {
	msgBox.Call(window, uintptr(unsafe.Pointer(utf(s))), uintptr(unsafe.Pointer(utf("VirtualBlend"))), 0x40)
}
func sm(h uintptr, m uint32, w, l uintptr) uintptr {
	r, _, _ := send.Call(h, uintptr(m), w, l)
	return r
}
func en(h uintptr, b bool) {
	var x uintptr
	if b {
		x = 1
	}
	enableWindow.Call(h, x)
}
func check(h uintptr, b bool) {
	var x uintptr
	if b {
		x = 1
	}
	sm(h, bmSet, x, 0)
}
func checked(h uintptr) bool { return sm(h, bmGet, 0, 0) == 1 }
func child(class, caption string, style uint32, x, y, w, h, id int) uintptr {
	style |= 0x40000000 // WS_CHILD
	if buildingPage < 0 || buildingPage == activePage {
		style |= 0x10000000
	}
	if buildingPage >= 0 {
		y += 36
	}
	r, _, _ := createWindow.Call(0, uintptr(unsafe.Pointer(utf(class))), uintptr(unsafe.Pointer(utf(caption))), uintptr(style), uintptr(x), uintptr(y), uintptr(w), uintptr(h), window, uintptr(id), instance, 0)
	if font != 0 {
		sm(r, 0x30, font, 1)
	}
	if buildingPage >= 0 && r != 0 {
		pageControls[buildingPage] = append(pageControls[buildingPage], r)
	}
	return r
}
func label(s string, x, y, w, h int) uintptr      { return child("STATIC", s, 0, x, y, w, h, 0) }
func button(s string, x, y, w, h, id int) uintptr { return child("BUTTON", s, 0x10000, x, y, w, h, id) }
func box(s string, x, y, w, h, id int) uintptr    { return child("BUTTON", s, 0x10003, x, y, w, h, id) }
func combo(x, y, w, id int) uintptr               { return child("COMBOBOX", "", 0x210003, x, y, w, 300, id) }
func track(x, y, w, id, min, max int) uintptr {
	h := child("msctls_trackbar32", "", 0x10010, x, y, w, 29, id)
	sm(h, tbRange, 1, uintptr(uint32(uint16(min))|uint32(uint16(max))<<16))
	return h
}
func progress(x, y, w int) uintptr {
	h := child("msctls_progress32", "", 1, x, y, w, 13, 0)
	sm(h, pbRange, 0, 100)
	return h
}
func fill(h uintptr, ds []Device, chosen string) {
	sm(h, cbReset, 0, 0)
	ix := -1
	for i, d := range ds {
		send.Call(h, cbAdd, 0, uintptr(unsafe.Pointer(utf(d.Name))))
		if d.ID == chosen {
			ix = i
		}
	}
	if ix < 0 && len(ds) > 0 {
		ix = 0
	}
	if ix >= 0 {
		sm(h, cbSet, uintptr(ix), 0)
	}
}
func selectID(h uintptr, ds []Device) string {
	i := int(sm(h, cbGet, 0, 0))
	if i < 0 || i >= len(ds) {
		return ""
	}
	return ds[i].ID
}
func pick(ds []Device, id string) string {
	for _, d := range ds {
		if d.ID == id {
			return id
		}
	}
	return ""
}
func listRefresh() {
	if engine.state.Load() != 0 || tester.busy.Load() {
		return
	}
	loading = true
	defer func() { loading = false }()
	cap, err := devices(1)
	if err != nil {
		text(statusLabel, err.Error())
		return
	}
	render, err := devices(0)
	if err != nil {
		text(statusLabel, err.Error())
		return
	}
	micDevices = []Device{{"", "No microphone", false}}
	desktopDevices = []Device{{"", "No desktop audio", false}}
	outputDevices = nil
	testDevices = nil
	oldTest := cfg.TestCapture
	for _, d := range cap {
		if d.Cable {
			testDevices = append(testDevices, d)
		} else {
			micDevices = append(micDevices, d)
		}
	}
	for _, d := range render {
		if d.Cable {
			outputDevices = append(outputDevices, d)
		} else {
			desktopDevices = append(desktopDevices, d)
		}
	}
	if cfg.Mic == "" && firstLoad {
		cfg.Mic = defaultID(1)
	}
	if cfg.Desktop == "" && firstLoad {
		cfg.Desktop = defaultID(0)
	}
	if cfg.Mic != "" && pick(micDevices, cfg.Mic) == "" {
		cfg.Mic = ""
	}
	if cfg.Desktop != "" && pick(desktopDevices, cfg.Desktop) == "" {
		cfg.Desktop = ""
	}
	fill(micCombo, micDevices, cfg.Mic)
	fill(desktopCombo, desktopDevices, cfg.Desktop)
	fill(outCombo, outputDevices, cfg.Output)
	fill(testCombo, testDevices, oldTest)
	if len(outputDevices) == 0 {
		text(statusLabel, "VB-CABLE not found. Install VB-CABLE, reboot, then refresh devices.")
		en(startBtn, false)
	} else if len(testDevices) == 0 {
		text(statusLabel, "CABLE Output not found. Enable it in Windows Sound settings.")
		en(startBtn, true)
	} else {
		text(statusLabel, "Ready — select audio sources and press Start.")
		en(startBtn, true)
	}
	firstLoad = false
	readConfig()
}

var firstLoad = true

func bounded(x, lo, hi int) int { return max(lo, min(hi, x)) }
func loadConfig() {
	cfg = defaults()
	dir, err := os.UserConfigDir()
	if err != nil {
		return
	}
	configPath = filepath.Join(dir, "VirtualBlend", "settings-v2.json")
	b, err := os.ReadFile(configPath)
	if os.IsNotExist(err) {
		b, err = os.ReadFile(filepath.Join(dir, "OutputMixer", "settings-v2.json"))
	}
	if err == nil {
		var c Config
		if json.Unmarshal(b, &c) == nil {
			cfg = c
			firstLoad = false
		}
	}
	if cfg.Apps == nil {
		cfg.Apps = map[string]AppOption{}
	}
	if cfg.Mode < 0 || cfg.Mode > 2 {
		cfg.Mode = modeDesktop
	}
	for i := range cfg.Channels {
		c := &cfg.Channels[i]
		c.Volume = bounded(c.Volume, 0, maxChannelVolume(i))
		c.Balance = bounded(c.Balance, -100, 100)
		c.Delay = bounded(c.Delay, 0, 2000)
	}
}
func saveConfig() {
	if configPath == "" {
		return
	}
	if os.MkdirAll(filepath.Dir(configPath), 0700) != nil {
		return
	}
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err == nil {
		_ = os.WriteFile(configPath, b, 0600)
	}
}
func readConfig() {
	cfg.Mic = selectID(micCombo, micDevices)
	cfg.Desktop = selectID(desktopCombo, desktopDevices)
	cfg.Output = selectID(outCombo, outputDevices)
	cfg.TestCapture = selectID(testCombo, testDevices)
	for i, c := range controls {
		delay, err := strconv.Atoi(get(c.delay))
		if err != nil {
			delay = cfg.Channels[i].Delay
		}
		cfg.Channels[i] = Channel{Enabled: checked(c.enabled), Mute: checked(c.mute), Mono: checked(c.mono), Locked: checked(c.locked), Volume: int(int32(sm(c.volume, tbGet, 0, 0))), Balance: int(int32(sm(c.balance, tbGet, 0, 0))), Delay: bounded(delay, 0, 2000)}
		if i == 0 {
			cfg.Channels[i].NoiseReduction = checked(noiseCheck) && noiseAvailable
			en(noiseCheck, noiseAvailable && !cfg.Channels[i].Locked)
		}
		o := cfg.Channels[i]
		text(c.volumeLabel, fmt.Sprintf("%d %%", o.Volume))
		text(c.balanceLabel, fmt.Sprintf("%+d", o.Balance))
		for _, h := range []uintptr{c.enabled, c.mute, c.mono, c.volume, c.balance, c.delay} {
			en(h, !o.Locked)
		}
	}
	engine.update(cfg.Channels)
}
func applyConfig() {
	loading = true
	defer func() { loading = false }()
	for i, c := range controls {
		o := cfg.Channels[i]
		check(c.enabled, o.Enabled)
		check(c.mute, o.Mute)
		check(c.mono, o.Mono)
		check(c.locked, o.Locked)
		if i == 0 {
			check(noiseCheck, o.NoiseReduction && noiseAvailable)
		}
		sm(c.volume, tbSet, 1, uintptr(o.Volume))
		sm(c.balance, tbSet, 1, uintptr(o.Balance))
		text(c.delay, strconv.Itoa(o.Delay))
	}
}
func channel(i, x int, title string) {
	child("BUTTON", title, 7, x, 102, 390, 272, 0)
	y := 128
	id := 100 + i*20
	c := &controls[i]
	c.enabled = box("Enabled", x+14, y, 85, 24, id)
	c.mute = box("Mute", x+108, y, 80, 24, id+1)
	c.mono = box("Mono", x+200, y, 80, 24, id+2)
	c.locked = box("Lock", x+290, y, 78, 24, id+3)
	label("Volume", x+14, y+38, 100, 20)
	c.volume = track(x+105, y+30, 212, id+4, 0, maxChannelVolume(i))
	c.volumeLabel = label("100 %", x+320, y+38, 62, 20)
	label("Balance L/R", x+14, y+82, 100, 20)
	c.balance = track(x+105, y+74, 212, id+5, -100, 100)
	c.balanceLabel = label("0", x+320, y+82, 60, 20)
	label("Delay", x+14, y+126, 100, 20)
	c.delay = child("EDIT", "0", 0x812080, x+110, y+120, 85, 26, id+6)
	label("ms (0–2000)", x+206, y+126, 158, 20)
	if i == 0 {
		noiseCheck = box("RNNoise AI (mono)", x+14, y+160, 190, 24, 150)
		noiseInstall = button("Install RNNoise", x+215, y+160, 157, 24, 151)
		noiseLabel = label("", x+14, y+190, 360, 35)
		c.meter = progress(x+14, y+224, 360)
	} else {
		label("Signal level", x+14, y+171, 110, 20)
		c.meter = progress(x+14, y+195, 360)
	}
}
func buildUI() {
	loading = true
	font, _, _ = gdi.NewProc("GetStockObject").Call(17)
	label("MICROPHONE", 18, 12, 390, 20)
	label("DESKTOP AUDIO / TEST PLAYBACK DEVICE", 422, 12, 390, 20)
	micCombo = combo(18, 36, 390, 10)
	desktopCombo = combo(422, 36, 390, 11)
	label("Select a physical microphone", 18, 68, 390, 22)
	label("Select your normal playback device", 422, 68, 390, 22)
	channel(0, 18, "Microphone")
	channel(1, 422, "Desktop audio")
	label("Virtual playback device (VB-CABLE)", 18, 389, 380, 20)
	outCombo = combo(18, 413, 390, 12)
	label("Mixed signal (before driver)", 422, 389, 390, 20)
	outputMeter = progress(422, 420, 390)
	startBtn = button("Start", 18, 456, 110, 36, 20)
	stopBtn = button("Stop", 138, 456, 100, 36, 21)
	refreshBtn = button("Refresh devices", 248, 456, 160, 36, 22)
	button("Rename Output", 422, 456, 180, 36, 23)
	button("Get VB-CABLE", 612, 456, 200, 36, 24)
	statusLabel = label("Ready", 18, 508, 794, 38)
	child("BUTTON", "TEST OUTPUT MICROPHONE (actual Windows capture)", 7, 18, 550, 794, 156, 0)
	testCombo = combo(32, 575, 375, 13)
	testMeter = progress(428, 584, 365)
	testRecord = button("Record 5 seconds", 32, 612, 160, 32, 25)
	testCancel = button("Cancel test", 202, 612, 116, 32, 26)
	testPlay = button("Play recording", 328, 612, 146, 32, 27)
	testLabel = label("Record while mixing; stop the mixer before playback.", 32, 656, 755, 40)
	label("Select CABLE Output (or renamed Output) as your microphone in other apps.", 18, 720, 794, 22)
	en(stopBtn, false)
	en(testCancel, false)
	en(testPlay, false)
	refreshNoiseUI()
	applyConfig()
	buildAppsUI()
	listRefresh()
	user.NewProc("SetTimer").Call(window, 1, 100, 0)
}
func refreshNoiseUI() {
	err := probeRNNoise()
	noiseAvailable = err == nil
	if noiseAvailable {
		text(noiseLabel, "Mic signal level | Peak protection on")
	} else {
		text(noiseLabel, "Mic signal level | Install RNNoise for AI reduction.")
	}
	en(noiseCheck, noiseAvailable && !cfg.Channels[0].Locked)
	en(noiseInstall, !noiseAvailable && !noiseInstalling && engine.state.Load() == 0 && !tester.busy.Load())
}
func updateUI() {
	select {
	case err := <-noiseInstallDone:
		noiseInstalling = false
		refreshNoiseUI()
		if err != nil {
			message("RNNoise installation failed: " + err.Error())
		} else if !noiseAvailable {
			message("RNNoise downloaded, but the library could not be loaded.")
		} else {
			check(noiseCheck, true)
			readConfig()
			saveConfig()
		}
	default:
	}
	en(noiseInstall, !noiseAvailable && !noiseInstalling && engine.state.Load() == 0 && !tester.busy.Load())
	updateAppsUI()
	state := engine.state.Load()
	if state != lastState {
		busy := state != 0
		for _, h := range []uintptr{micCombo, desktopCombo, outCombo, refreshBtn} {
			en(h, !busy)
		}
		en(startBtn, !busy && len(outputDevices) > 0 && !tester.busy.Load())
		en(stopBtn, busy)
		lastState = state
	}
	if v := engine.message.Load(); v != nil {
		if s := v.(string); s != "" && s != lastStatus {
			text(statusLabel, s)
			lastStatus = s
		}
	}
	testing := tester.busy.Load()
	en(testCombo, !testing)
	en(testRecord, !testing && len(testDevices) > 0 && state == 2)
	en(testCancel, testing)
	en(testPlay, !testing && state == 0 && tester.hasRecording())
	en(refreshBtn, !testing && state == 0)
	en(startBtn, !testing && !noiseInstalling && state == 0 && len(outputDevices) > 0)
	if v := tester.message.Load(); v != nil {
		if s := v.(string); s != lastTestStatus {
			text(testLabel, s)
			lastTestStatus = s
		}
	}
	sm(testMeter, pbSet, uintptr(bounded(int(math.Float32frombits(tester.level.Load())*100), 0, 100)), 0)
	for i, h := range []uintptr{controls[0].meter, controls[1].meter, outputMeter} {
		p := math.Float32frombits(engine.levels[i].Load())
		sm(h, pbSet, uintptr(bounded(int(p*100), 0, 100)), 0)
	}
}
func wnd(h uintptr, m uint32, w, l uintptr) uintptr {
	switch m {
	case 0x004e: // WM_NOTIFY: native tab selection changed
		if l != 0 {
			n := (*notifyHeader)(unsafe.Pointer(l))
			if n.From == mainTabs && n.Code == -551 { // TCN_SELCHANGE
				showMainPage(int(sm(mainTabs, 0x130b, 0, 0)))
				return 0
			}
		}
	case wmCommand:
		if loading {
			return 0
		}
		id := int(w & 0xffff)
		notification := int(w >> 16 & 0xffff)
		if id >= 240 && id <= 254 {
			sceneCommand(id, notification)
			return 0
		}
		if id >= 220 && id <= 234 {
			filterCommand(id, notification)
			return 0
		}
		if id >= 201 && id <= 213 {
			if notification == 0 && id >= 203 && id != 205 && id != 206 && id != 211 {
				cameraCommand(id)
			}
			return 0
		}
		switch id {
		case 310:
			if notification == 0 {
				cfg.ShowCameraDiagnostics = checked(cameraDiagnosticsToggle)
				saveConfig()
				updateCameraUI()
			}
		case 150:
			if notification == 0 {
				readConfig()
				saveConfig()
			}
		case 151:
			if !noiseInstalling && engine.state.Load() == 0 && !tester.busy.Load() {
				noiseInstalling = true
				en(noiseInstall, false)
				en(startBtn, false)
				text(noiseLabel, "Downloading and verifying RNNoise...")
				go func() { noiseInstallDone <- installRNNoise() }()
			}
		case 20:
			if engine.state.Load() == 0 && !tester.busy.Load() && !noiseInstalling {
				readConfig()
				if cfg.Output == "" || cfg.Mic == "" && cfg.Desktop == "" && cfg.Mode == modeDesktop {
					message("Select CABLE Input and at least one audio source.")
					return 0
				}
				if cfg.Mode == modeDesktop && cfg.Output == cfg.Desktop {
					message("Desktop audio cannot use CABLE Input.")
					return 0
				}
				saveConfig()
				engine.start(cfg)
				updateUI()
			}
		case 40:
			if notification == 1 && engine.state.Load() == 0 {
				cfg.Mode = int(sm(modeCombo, cbGet, 0, 0))
				rebuildAppsList()
				saveConfig()
			}
		case 41:
			if notification == 1 {
				selectedApp = selectedName()
				updateAppControls()
			}
		case 42:
			refreshApps(true)
		case 43, 44:
			if notification == 0 {
				saveAppControls()
				saveConfig()
			}
		case 21:
			tester.cancel()
			engine.halt()
		case 22:
			readConfig()
			engine.status("")
			lastStatus = ""
			listRefresh()
		case 23:
			message("In the Recording tab, right-click CABLE Output, select Properties, change its name to Output and click OK. Then click Refresh devices. You can select Output as your microphone in other applications.")
			if err := exec.Command("control.exe", "mmsys.cpl,,1").Start(); err != nil {
				message(err.Error())
			}
		case 24:
			if err := exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", "https://vb-audio.com/Cable/").Start(); err != nil {
				message("Download VB-CABLE from https://vb-audio.com/Cable/")
			}
		case 25:
			if engine.state.Load() == 2 && !tester.busy.Load() {
				readConfig()
				if cfg.TestCapture != "" {
					tester.record(cfg.TestCapture)
				}
			}
		case 26:
			tester.cancel()
		case 27:
			if engine.state.Load() == 0 && !tester.busy.Load() {
				readConfig()
				dest := cfg.Desktop
				if dest == "" {
					dest = defaultID(0)
				}
				if pick(desktopDevices, dest) == "" || dest == "" {
					message("Select a physical playback device first.")
				} else {
					tester.play(dest)
				}
			}
		default:
			if id >= 100 && id < 140 && notification == 0 || id >= 100 && id < 140 && notification == 0x300 || id >= 10 && id <= 13 && notification == 1 {
				readConfig()
			}
		}
		return 0
	case wmHScroll:
		if !loading {
			if l == appVolume {
				saveAppControls()
				if w&0xffff == 8 || w&0xffff == 4 {
					saveConfig()
				}
			} else {
				readConfig()
			}
		}
		return 0
	case wmTimer:
		updateUI()
		updateCameraUI()
		return 0
	case wmClose:
		if camSetupRunning {
			message("Camera setup is still running. Complete or cancel the Windows prompt first.")
			return 0
		}
		if camCancel != nil {
			camCancel()
		}
		readConfig()
		saveConfig()
		tester.cancel()
		engine.halt()
		if engine.done != nil {
			<-engine.done
		}
		if tester.done != nil {
			<-tester.done
		}
		if camDone != nil {
			select {
			case <-camDone:
			case <-time.After(2 * time.Second):
			}
		}
		user.NewProc("DestroyWindow").Call(h)
		return 0
	case wmDestroy:
		user.NewProc("PostQuitMessage").Call(0)
		return 0
	}
	r, _, _ := defWindow.Call(h, uintptr(m), w, l)
	return r
}

type wndClass struct {
	Style                              uint32
	WndProc                            uintptr
	ClsExtra, WndExtra                 int32
	Instance, Icon, Cursor, Background uintptr
	Menu, Class                        *uint16
}
type msg struct {
	Hwnd           uintptr
	Message        uint32
	WParam, LParam uintptr
	Time           uint32
	X, Y           int32
	Private        uint32
}

func main() {
	if len(os.Args) == 2 && (os.Args[1] == "--install-camera" || os.Args[1] == "--uninstall-camera") {
		runtime.LockOSThread()
		if err := cameraInstallAction(os.Args[1] == "--uninstall-camera"); err != nil {
			message(err.Error())
			os.Exit(1)
		}
		os.Exit(0)
	}
	runtime.LockOSThread()
	r, _, _ := coInit.Call(0, 2)
	if failed(r) {
		message("Could not initialize Windows COM")
		return
	}
	defer coUninit.Call()
	var ic = [2]uint32{8, 0x2c}
	common.NewProc("InitCommonControlsEx").Call(uintptr(unsafe.Pointer(&ic[0])))
	instance, _, _ = kernel.NewProc("GetModuleHandleW").Call(0)
	cursor, _, _ := user.NewProc("LoadCursorW").Call(0, 32512)
	class := utf("VirtualBlendNativeWindow")
	wc := wndClass{WndProc: syscall.NewCallback(wnd), Instance: instance, Cursor: cursor, Background: 16, Class: class}
	reg, _, _ := user.NewProc("RegisterClassW").Call(uintptr(unsafe.Pointer(&wc)))
	if reg == 0 {
		message("Could not register window")
		return
	}
	width, height := 1234, 841
	loadConfig()
	window, _, _ = createWindow.Call(0, uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(utf("VirtualBlend"))), 0x00ca0000, 0x80000000, 0x80000000, uintptr(width), uintptr(height), 0, 0, instance, 0)
	if window == 0 {
		message("Could not create window")
		return
	}
	font, _, _ = gdi.NewProc("GetStockObject").Call(17)
	buildMainTabs()
	buildingPage = 0
	buildUI()
	buildingPage = 1
	cameraUI()
	buildingPage = 2
	buildSettingsUI()
	buildingPage = -1
	if len(os.Args) > 1 && os.Args[1] == "--camera" {
		showMainPage(1)
	}
	user.NewProc("ShowWindow").Call(window, 5)
	user.NewProc("UpdateWindow").Call(window)
	var m msg
	for {
		r, _, _ := user.NewProc("GetMessageW").Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		if k, _, _ := user.NewProc("IsDialogMessageW").Call(window, uintptr(unsafe.Pointer(&m))); k != 0 {
			continue
		}
		user.NewProc("TranslateMessage").Call(uintptr(unsafe.Pointer(&m)))
		user.NewProc("DispatchMessageW").Call(uintptr(unsafe.Pointer(&m)))
	}
}
