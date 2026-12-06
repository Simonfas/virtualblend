//go:build windows

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"unsafe"
)

var windowCombo, windowRefresh, previewToggle, previewHWND uintptr
var filterList, filterType, filterEnabled, filterFile, filterFileLabel uintptr
var filterLabels, filterEdits [4]uintptr
var filterEntries []VideoFilter
var filterCompiled []compiledFilter
var filterSnapshot atomic.Pointer[[]compiledFilter]
var previewFrame atomic.Pointer[videoPreview]
var previewLast *videoPreview
var livePreviewEnabled atomic.Bool
var windowChoices []captureWindow
var filterButtons []uintptr

type captureWindow struct {
	hwnd uintptr
	pid  uint32
	name string
}
type videoPreview struct {
	b    []byte
	w, h int
}
type winRect struct{ left, top, right, bottom int32 }

func windowPID(hwnd uintptr) uint32 {
	var pid uint32
	user.NewProc("GetWindowThreadProcessId").Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	return pid
}

var windowEnumCallback = syscall.NewCallback(func(hwnd, l uintptr) uintptr {
	if hwnd == window || windowPID(hwnd) == uint32(os.Getpid()) {
		return 1
	}
	v, _, _ := user.NewProc("IsWindowVisible").Call(hwnd)
	if v == 0 {
		return 1
	}
	var title [512]uint16
	getText.Call(hwnd, uintptr(unsafe.Pointer(&title[0])), uintptr(len(title)))
	s := strings.TrimSpace(syscall.UTF16ToString(title[:]))
	if s != "" {
		windowChoices = append(windowChoices, captureWindow{hwnd, windowPID(hwnd), s})
	}
	return 1
})

func refreshWindows() {
	var old uintptr
	i := int(sm(windowCombo, cbGet, 0, 0))
	if i >= 0 && i < len(windowChoices) {
		old = windowChoices[i].hwnd
	}
	windowChoices = nil

	user.NewProc("EnumWindows").Call(windowEnumCallback, 0)
	sm(windowCombo, cbReset, 0, 0)
	idx := -1
	for i, c := range windowChoices {
		sm(windowCombo, cbAdd, 0, pstr(fmt.Sprintf("%s [PID %d]", c.name, c.pid)))
		if c.hwnd == old {
			idx = i
		}
	}
	if idx >= 0 {
		sm(windowCombo, cbSet, uintptr(idx), 0)
	}
}
func selectedWindow() (captureWindow, bool) {
	i := int(sm(windowCombo, cbGet, 0, 0))
	if i < 0 || i >= len(windowChoices) {
		return captureWindow{}, false
	}
	return windowChoices[i], true
}
func filterPath() string { return filepath.Join(filepath.Dir(configPath), "video-filters.json") }
func saveVideoFilters() {
	if configPath == "" {
		return
	}
	b, e := json.MarshalIndent(filterEntries, "", "  ")
	if e == nil {
		if e = os.MkdirAll(filepath.Dir(filterPath()), 0755); e == nil {
			e = os.WriteFile(filterPath(), b, 0600)
		}
	}
	if e != nil {
		message("Could not save video filters: " + e.Error())
	}
}
func loadVideoFilters() {
	if configPath == "" {
		return
	}
	b, e := os.ReadFile(filterPath())
	if e != nil || len(b) > 1<<20 {
		return
	}
	var list []VideoFilter
	if json.Unmarshal(b, &list) != nil {
		return
	}
	for _, f := range list {
		if len(filterEntries) >= 12 {
			break
		}
		if _, ok := specFor(f.Kind); !ok {
			continue
		}
		c, e := compileVideoFilter(f)
		if e != nil {
			f.Enabled = false
		}
		filterEntries = append(filterEntries, f)
		filterCompiled = append(filterCompiled, c)
	}
	publishFilters()
}
func publishFilters() {
	list := make([]compiledFilter, 0, len(filterEntries))
	for i, f := range filterEntries {
		if f.Enabled {
			list = append(list, filterCompiled[i])
		}
	}
	filterSnapshot.Store(&list)
}
func readEdit(h uintptr) string {
	var b [4096]uint16
	getText.Call(h, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	return syscall.UTF16ToString(b[:])
}
func filterSelection() int {
	i := int(sm(filterList, 0x188, 0, 0))
	if i < 0 || i >= len(filterEntries) {
		return -1
	}
	return i
}
func redrawFilters(index int) {
	sm(filterList, 0x184, 0, 0)
	for _, f := range filterEntries {
		prefix := "[On] "
		if !f.Enabled {
			prefix = "[Off] "
		}
		sm(filterList, 0x180, 0, pstr(prefix+f.Kind))
	}
	if index >= 0 && index < len(filterEntries) {
		sm(filterList, 0x186, uintptr(index), 0)
	}
	showFilter()
}
func showFilter() {
	i := filterSelection()
	var f VideoFilter
	var spec filterSpec
	if i >= 0 {
		f = filterEntries[i]
		spec, _ = specFor(f.Kind)
	}
	for j, h := range filterEdits {
		text(filterLabels[j], spec.Labels[j])
		text(h, f.Values[j])
		en(h, i >= 0 && spec.Labels[j] != "")
	}
	text(filterFile, f.File)
	en(filterFile, i >= 0 && spec.File)
	fileLabel := "File path (LUT: .cube / Image: PNG or JPEG)"
	if !spec.File {
		fileLabel = "File path (not used by this filter)"
	}
	text(filterFileLabel, fileLabel)
	check(filterEnabled, f.Enabled)
	en(filterEnabled, i >= 0)
	for _, h := range filterButtons {
		en(h, i >= 0)
	}
}
func filterCommand(id, notification int) {
	if id == 222 {
		if notification == 1 {
			showFilter()
		}
		return
	}
	if notification != 0 {
		return
	}
	i := filterSelection()
	switch id {
	case 221:
		if len(filterEntries) >= 12 {
			message("Maximum 12 filters.")
			return
		}
		j := int(sm(filterType, cbGet, 0, 0))
		if j < 0 || j >= len(filterSpecs) {
			return
		}
		f := defaultFilter(filterSpecs[j].Name)
		c, e := compileVideoFilter(f)
		if e != nil {
			f.Enabled = false
		}
		filterEntries = append(filterEntries, f)
		filterCompiled = append(filterCompiled, c)
		i = len(filterEntries) - 1
	case 223:
		if i < 0 {
			return
		}
		filterEntries = append(filterEntries[:i], filterEntries[i+1:]...)
		filterCompiled = append(filterCompiled[:i], filterCompiled[i+1:]...)
		if i >= len(filterEntries) {
			i = len(filterEntries) - 1
		}
	case 224, 225:
		if i < 0 {
			return
		}
		j := i - 1
		if id == 225 {
			j = i + 1
		}
		if j < 0 || j >= len(filterEntries) {
			return
		}
		filterEntries[i], filterEntries[j] = filterEntries[j], filterEntries[i]
		filterCompiled[i], filterCompiled[j] = filterCompiled[j], filterCompiled[i]
		i = j
	case 226:
		if i < 0 {
			return
		}
		f := filterEntries[i]
		f.Enabled = checked(filterEnabled)
		for j, h := range filterEdits {
			f.Values[j] = readEdit(h)
		}
		f.File = strings.Trim(strings.TrimSpace(readEdit(filterFile)), "\"")
		c, e := compileVideoFilter(f)
		if e != nil && f.Enabled {
			message(e.Error())
			return
		}
		filterEntries[i] = f
		filterCompiled[i] = c
	case 227:
		if i < 0 {
			return
		}
		f := defaultFilter(filterEntries[i].Kind)
		c, e := compileVideoFilter(f)
		if e != nil {
			f.Enabled = false
		}
		filterEntries[i] = f
		filterCompiled[i] = c
	default:
		return
	}
	updateSceneFilters()
	redrawFilters(i)
}
func buildAdvancedVideoUI() {
	label("Window Capture (base source or add as a layer)", 18, 428, 510, 20)
	windowCombo = combo(18, 450, 390, 211)
	windowRefresh = button("Refresh windows", 418, 449, 110, 27, 212)
	previewToggle = box("Enable Live Preview", 18, 493, 510, 32, 213)
	check(previewToggle, true)
	livePreviewEnabled.Store(true)
	label("LIVE PREVIEW — processed camera output", 555, 12, 620, 20)
	previewClass := utf("VirtualBlendPreview")
	cursor, _, _ := user.NewProc("LoadCursorW").Call(0, 32512)
	wc := wndClass{WndProc: syscall.NewCallback(previewWnd), Instance: instance, Cursor: cursor, Background: 0, Class: previewClass}
	user.NewProc("RegisterClassW").Call(uintptr(unsafe.Pointer(&wc)))
	previewHWND = child("VirtualBlendPreview", "", 0, 555, 35, 620, 280, 0)
	sceneFilterLabel = label("VIDEO FILTERS — Base video source", 555, 324, 620, 20)
	filterType = combo(555, 348, 335, 220)
	for _, s := range filterSpecs {
		sm(filterType, cbAdd, 0, pstr(s.Name))
	}
	sm(filterType, cbSet, 0, 0)
	button("Add filter", 900, 347, 275, 28, 221)
	filterList = child("LISTBOX", "", 0x00a10001, 555, 382, 335, 131, 222)
	filterButtons = append(filterButtons, button("Remove", 900, 382, 275, 27, 223), button("Move up", 900, 414, 135, 27, 224), button("Move down", 1040, 414, 135, 27, 225), button("Reset filter", 900, 447, 275, 27, 227))
	filterEnabled = box("Enabled (apply to update)", 900, 480, 275, 28, 228)
	for i := 0; i < 4; i++ {
		x := 555 + (i%2)*315
		y := 524 + (i/2)*58
		filterLabels[i] = label("", x, y, 305, 20)
		filterEdits[i] = child("EDIT", "", 0x00810080, x, y+21, 305, 25, 230+i)
	}
	filterFileLabel = label("", 555, 640, 620, 20)
	filterFile = child("EDIT", "", 0x00810080, 555, 661, 620, 25, 234)
	filterButtons = append(filterButtons, button("Apply filter settings (live)", 555, 695, 620, 32, 226))
	label("Base keys fade to black; layer keys reveal the underlying video.", 555, 733, 620, 20)
	loadVideoFilters()
	redrawFilters(-1)
}
func previewWnd(h uintptr, m uint32, w, l uintptr) uintptr {
	if sceneMouse(h, m, l) {
		return 0
	}
	if m == 0x14 {
		return 1
	}
	if m == 0xf {
		var ps [80]byte
		dc, _, _ := user.NewProc("BeginPaint").Call(h, uintptr(unsafe.Pointer(&ps[0])))
		var r winRect
		user.NewProc("GetClientRect").Call(h, uintptr(unsafe.Pointer(&r)))
		gdi.NewProc("PatBlt").Call(dc, 0, 0, uintptr(r.right), uintptr(r.bottom), 0x42)
		if f := previewFrame.Load(); f != nil && livePreviewEnabled.Load() {
			x, y, dw, dh := fillBounds(f.w, f.h, int(r.right), int(r.bottom))
			if dw > 0 && dh > 0 {
				info := [10]uint32{40, uint32(f.w), uint32(int32(-f.h)), 0x00200001}
				gdi.NewProc("StretchDIBits").Call(dc, uintptr(x), uintptr(y), uintptr(dw), uintptr(dh), 0, 0, uintptr(f.w), uintptr(f.h), uintptr(unsafe.Pointer(&f.b[0])), uintptr(unsafe.Pointer(&info[0])), 0, 0xcc0020)
			}
			runtime.KeepAlive(f)
		}
		drawSceneOutline(dc, h)
		user.NewProc("EndPaint").Call(h, uintptr(unsafe.Pointer(&ps[0])))
		return 0
	}
	r, _, _ := defWindow.Call(h, uintptr(m), w, l)
	return r
}
func publishPreview(b []byte, w, h int) {
	if !livePreviewEnabled.Load() {
		return
	}
	pw := min(w, 480)
	ph := max(1, h*pw/w)
	f := &videoPreview{make([]byte, pw*ph*4), pw, ph}
	for y := 0; y < ph; y++ {
		for x := 0; x < pw; x++ {
			i := (y*pw + x) * 4
			j := (y*h/ph*w + x*w/pw) * 3
			copy(f.b[i:i+3], b[j:j+3])
		}
	}
	if livePreviewEnabled.Load() {
		previewFrame.Store(f)
	}
}
func updatePreview() {
	f := previewFrame.Load()
	if f != previewLast && activePage == 1 {
		previewLast = f
		user.NewProc("InvalidateRect").Call(previewHWND, 0, 0)
	}
}
