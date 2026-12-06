//go:build windows

package main

import (
	"fmt"
	"runtime"
	"sort"
	"strings"
	"time"
	"unsafe"
)

var modeCombo, appsList, appsRefresh, appIncluded, appMute, appVolume, appVolumeLabel, appMeter, appStatusLabel, appHint uintptr
var appTargets []AppTarget
var appNames []string
var selectedApp string
var appScan time.Time
var appScanError string

type scanResult struct {
	targets []AppTarget
	err     error
}

var scanResults = make(chan scanResult, 1)
var scanning bool

func buildAppsUI() {
	child("BUTTON", "APPLICATION AUDIO", 7, 826, 12, 370, 695, 0)
	label("Capture mode", 842, 36, 330, 20)
	modeCombo = combo(842, 58, 338, 40)
	for _, s := range []string{"Full desktop (unfiltered)", "Selected applications only", "Desktop (individual app controls)"} {
		send.Call(modeCombo, cbAdd, 0, uintptr(unsafe.Pointer(utf(s))))
	}
	sm(modeCombo, cbSet, uintptr(cfg.Mode), 0)
	appHint = label("", 842, 91, 338, 48)
	appsList = child("LISTBOX", "", 0xA10001, 842, 146, 338, 326, 41)
	appsRefresh = button("Refresh applications", 842, 481, 338, 30, 42)
	appIncluded = box("Include in output", 842, 522, 173, 24, 43)
	appMute = box("Mute", 1024, 522, 150, 24, 44)
	label("App volume", 842, 556, 100, 20)
	appVolume = track(940, 548, 172, 45, 0, 200)
	appVolumeLabel = label("100 %", 1122, 556, 59, 20)
	appMeter = progress(842, 594, 338)
	appStatusLabel = label("", 842, 618, 338, 72)
	refreshApps(true)
	updateAppControls()
}
func selectedName() string {
	i := int(sm(appsList, 0x188, 0, 0))
	if i >= 0 && i < len(appNames) {
		return appNames[i]
	}
	return ""
}
func refreshApps(force bool) {
	select {
	case result := <-scanResults:
		scanning = false
		applyScan(result.targets, result.err, force)
	default:
	}
	if scanning || (!force && time.Since(appScan) < 2*time.Second) {
		return
	}
	scanning = true
	appScan = time.Now()
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		h, _, _ := coInit.Call(0, 0)
		if failed(h) {
			scanResults <- scanResult{err: hr(h, "Audio session discovery COM")}
			return
		}
		defer coUninit.Call()
		ts, err := discoverApps()
		scanResults <- scanResult{ts, err}
	}()
}
func applyScan(ts []AppTarget, err error, force bool) {
	if err != nil {
		appScanError = err.Error()
		return
	}
	appScanError = ""
	appTargets = ts
	seen := map[string]bool{}
	for _, a := range ts {
		seen[a.Name] = true
	}
	for a := range cfg.Apps {
		seen[a] = true
	}
	names := make([]string, 0, len(seen))
	for a := range seen {
		names = append(names, a)
	}
	sort.Strings(names)
	changed := strings.Join(names, "\x00") != strings.Join(appNames, "\x00")
	if changed || force {
		appNames = names
		rebuildAppsList()
	}
	engine.setApps(appTargets, cfg.Apps)
}
func rebuildAppsList() {
	old := loading
	loading = true
	defer func() { loading = old }()
	sm(appsList, 0x184, 0, 0)
	ix := -1
	for i, name := range appNames {
		o := appOption(cfg.Apps, name)
		mark := ""
		if cfg.Mode == modeSelected {
			if o.Included {
				mark = "[Included] "
			} else {
				mark = "[Excluded] "
			}
		}
		if o.Mute {
			mark += "[Muted] "
		}
		line := fmt.Sprintf("%s%s — %d%%", mark, name, o.Volume)
		send.Call(appsList, 0x180, 0, uintptr(unsafe.Pointer(utf(line))))
		if name == selectedApp {
			ix = i
		}
	}
	if ix < 0 && len(appNames) > 0 {
		ix = 0
		selectedApp = appNames[0]
	}
	if ix >= 0 {
		sm(appsList, 0x186, uintptr(ix), 0)
	} else {
		selectedApp = ""
	}
	updateAppControls()
}
func updateAppControls() {
	old := loading
	loading = true
	defer func() { loading = old }()
	active := cfg.Mode != modeDesktop && selectedApp != ""
	en(appIncluded, active && cfg.Mode == modeSelected)
	en(appMute, active)
	en(appVolume, active)
	switch cfg.Mode {
	case modeSelected:
		text(appHint, "Only included apps are sent to Output. Start playing audio to discover an app.")
	case modeAllApps:
		text(appHint, "All detected audio apps are included. Adjust each app independently.")
	default:
		text(appHint, "Capture the chosen playback device, including system sounds. No individual app control.")
	}
	o := appOption(cfg.Apps, selectedApp)
	check(appIncluded, cfg.Mode == modeAllApps || o.Included)
	check(appMute, o.Mute)
	sm(appVolume, tbSet, 1, uintptr(o.Volume))
	text(appVolumeLabel, fmt.Sprintf("%d %%", o.Volume))
}
func saveAppControls() {
	if selectedApp == "" || cfg.Mode == modeDesktop {
		return
	}
	o := appOption(cfg.Apps, selectedApp)
	if cfg.Mode == modeSelected {
		o.Included = checked(appIncluded)
	}
	o.Mute = checked(appMute)
	o.Volume = int(sm(appVolume, tbGet, 0, 0))
	cfg.Apps[selectedApp] = o
	text(appVolumeLabel, fmt.Sprintf("%d %%", o.Volume))
	engine.setApps(appTargets, cfg.Apps)
	// Update only the selected row to avoid resetting the list while dragging a slider.
	ix := int(sm(appsList, 0x188, 0, 0))
	if ix >= 0 && ix < len(appNames) {
		mark := ""
		if cfg.Mode == modeSelected {
			if o.Included {
				mark = "[Included] "
			} else {
				mark = "[Excluded] "
			}
		}
		if o.Mute {
			mark += "[Muted] "
		}
		line := fmt.Sprintf("%s%s — %d%%", mark, selectedApp, o.Volume)
		old := loading
		loading = true
		sm(appsList, 0x182, uintptr(ix), 0)
		send.Call(appsList, 0x181, uintptr(ix), uintptr(unsafe.Pointer(utf(line))))
		sm(appsList, 0x186, uintptr(ix), 0)
		loading = old
	}
}
func updateAppsUI() {
	refreshApps(false)
	en(modeCombo, engine.state.Load() == 0 && !tester.busy.Load())
	status, p := engine.appInfo(selectedApp)
	if cfg.Mode == modeDesktop {
		status = "Individual controls are disabled in full desktop mode."
		p = 0
	} else if appScanError != "" {
		status = appScanError
	} else if selectedApp == "" {
		status = "No audio applications found. Play audio, then refresh."
	} else if status == "" {
		status = "Not capturing / waiting for audio session."
	}
	text(appStatusLabel, status)
	sm(appMeter, pbSet, uintptr(bounded(int(p*100), 0, 100)), 0)
}
