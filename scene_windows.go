//go:build windows

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unsafe"
)

const maxSceneLayers = 6

type sceneLayer struct {
	ID       int
	Name     string
	Rect     LayerRect
	Opacity  int
	Visible  bool
	Filters  []VideoFilter
	target   captureWindow
	compiled []compiledFilter
	revision uint64
}
type renderLayer struct {
	ID       int
	Rect     LayerRect
	Opacity  int
	Target   captureWindow
	Filters  []compiledFilter
	Revision uint64
}

var sceneLayers []sceneLayer
var sceneSnapshot atomic.Pointer[[]renderLayer]
var nextLayerID = 1
var editingLayer = -1 // -1 is the base source
var baseEntries []VideoFilter
var baseCompiled []compiledFilter
var sceneList, sceneVisible, sceneFilterLabel uintptr
var sceneEdits [5]uintptr
var sceneControls []uintptr

func scenePath() string { return filepath.Join(filepath.Dir(configPath), "video-scene.json") }
func saveScene() {
	if configPath == "" {
		return
	}
	b, e := json.MarshalIndent(sceneLayers, "", "  ")
	if e == nil {
		e = os.MkdirAll(filepath.Dir(scenePath()), 0755)
	}
	if e == nil {
		e = os.WriteFile(scenePath(), b, 0600)
	}
	if e != nil {
		message("Could not save scene: " + e.Error())
	}
}
func loadScene() {
	if configPath == "" {
		return
	}
	b, e := os.ReadFile(scenePath())
	if e != nil || len(b) > 1<<20 {
		return
	}
	var list []sceneLayer
	if json.Unmarshal(b, &list) != nil {
		return
	}
	for _, l := range list {
		if len(sceneLayers) >= maxSceneLayers {
			break
		}
		l.ID = nextLayerID
		nextLayerID++
		l.Rect = normalizeLayer(l.Rect)
		l.Opacity = sceneClamp(l.Opacity, 0, 100)
		l.target = captureWindow{}
		if len(l.Filters) > 12 {
			l.Filters = l.Filters[:12]
		}
		for i := range l.Filters {
			c, e := compileVideoFilter(l.Filters[i])
			if e != nil {
				l.Filters[i].Enabled = false
			}
			l.compiled = append(l.compiled, c)
		}
		sceneLayers = append(sceneLayers, l)
	}
	publishScene()
}
func publishScene() {
	snap := make([]renderLayer, 0, len(sceneLayers))
	for _, l := range sceneLayers {
		if !l.Visible || l.Opacity == 0 || l.target.hwnd == 0 {
			continue
		}
		fs := make([]compiledFilter, 0, len(l.Filters))
		for i, f := range l.Filters {
			if f.Enabled {
				fs = append(fs, l.compiled[i])
			}
		}
		snap = append(snap, renderLayer{l.ID, l.Rect, l.Opacity, l.target, fs, l.revision})
	}
	sceneSnapshot.Store(&snap)
}
func sceneSelected() int { return int(sm(sceneList, 0x188, 0, 0)) - 1 }
func selectSceneLayer(i int) {
	if i < 0 || i >= len(sceneLayers) {
		editingLayer = -1
		filterEntries = baseEntries
		filterCompiled = baseCompiled
		text(sceneFilterLabel, "VIDEO FILTERS — Base video source")
	} else {
		editingLayer = i
		filterEntries = sceneLayers[i].Filters
		filterCompiled = sceneLayers[i].compiled
		text(sceneFilterLabel, "VIDEO FILTERS — "+sceneLayers[i].Name)
	}
	redrawFilters(-1)
	showSceneProperties()
	user.NewProc("InvalidateRect").Call(previewHWND, 0, 0)
}
func updateSceneFilters() {
	if editingLayer >= 0 && editingLayer < len(sceneLayers) {
		l := &sceneLayers[editingLayer]
		l.Filters = filterEntries
		l.compiled = filterCompiled
		l.revision++
		publishScene()
		saveScene()
	} else {
		baseEntries = filterEntries
		baseCompiled = filterCompiled
		publishFilters()
		saveVideoFilters()
	}
}
func redrawScene(i int) {
	sm(sceneList, 0x184, 0, 0)
	sm(sceneList, 0x180, 0, pstr("Base video source (webcam / desktop / window)"))
	for _, l := range sceneLayers {
		prefix := "[On] "
		if !l.Visible {
			prefix = "[Off] "
		}
		if l.target.hwnd == 0 {
			prefix = "[Reconnect] "
		}
		sm(sceneList, 0x180, 0, pstr(prefix+l.Name))
	}
	i = sceneClamp(i, -1, len(sceneLayers)-1)
	sm(sceneList, 0x186, uintptr(i+1), 0)
	selectSceneLayer(i)
}
func showSceneProperties() {
	i := editingLayer
	ok := i >= 0 && i < len(sceneLayers)
	for _, c := range sceneControls {
		en(c, ok)
	}
	en(sceneVisible, ok)
	for _, c := range sceneEdits {
		en(c, ok)
	}
	if !ok {
		for _, c := range sceneEdits {
			text(c, "")
		}
		check(sceneVisible, false)
		return
	}
	l := sceneLayers[i]
	for j, v := range []int{l.Rect.X, l.Rect.Y, l.Rect.W, l.Rect.H, l.Opacity} {
		if j < 4 {
			text(sceneEdits[j], fmt.Sprintf("%.1f", float64(v)/10))
		} else {
			text(sceneEdits[j], strconv.Itoa(v))
		}
	}
	check(sceneVisible, l.Visible)
}
func buildSceneUI() {
	label("SCENE LAYERS — top row is background; last layer is front", 18, 530, 510, 20)
	sceneList = child("LISTBOX", "", 0x00a10001, 18, 552, 510, 65, 240)
	button("Add window", 18, 620, 120, 26, 241)
	sceneControls = append(sceneControls, button("Reconnect", 143, 620, 120, 26, 242), button("Remove", 268, 620, 125, 26, 243), button("Back", 398, 620, 62, 26, 244), button("Front", 465, 620, 63, 26, 245))
	for i, n := range []string{"X %", "Y %", "Width %", "Height %", "Opacity %"} {
		x := 18 + i*103
		label(n, x, 650, 98, 19)
		sceneEdits[i] = child("EDIT", "", 0x00810080, x, 670, 98, 24, 250+i)
	}
	sceneVisible = box("Visible", 18, 699, 115, 27, 246)
	sceneControls = append(sceneControls, button("Apply transform", 140, 699, 388, 27, 247))
	label("Drag layer in preview; drag its bottom-right corner to resize.", 18, 733, 510, 20)
	baseEntries = filterEntries
	baseCompiled = filterCompiled
	loadScene()
	redrawScene(-1)
}
func sceneCommand(id, n int) {
	if id == 240 {
		if n == 1 {
			selectSceneLayer(sceneSelected())
		}
		return
	}
	if n != 0 {
		return
	}
	i := editingLayer
	switch id {
	case 241:
		if len(sceneLayers) >= maxSceneLayers {
			message("Maximum six window layers.")
			return
		}
		c, ok := selectedWindow()
		if !ok {
			message("Refresh windows and select a window to add.")
			return
		}
		offset := min(600, 50+len(sceneLayers)*70)
		sceneLayers = append(sceneLayers, sceneLayer{ID: nextLayerID, Name: c.name, Rect: LayerRect{offset, offset, 400, 400}, Opacity: 100, Visible: true, target: c})
		nextLayerID++
		i = len(sceneLayers) - 1
	case 242:
		if i < 0 {
			return
		}
		c, ok := selectedWindow()
		if !ok {
			message("Select a window to reconnect this layer.")
			return
		}
		sceneLayers[i].target = c
		sceneLayers[i].Name = c.name
		sceneLayers[i].revision++
	case 243:
		if i < 0 {
			return
		}
		sceneLayers = append(sceneLayers[:i], sceneLayers[i+1:]...)
		i = min(i, len(sceneLayers)-1)
	case 244, 245:
		if i < 0 {
			return
		}
		j := i - 1
		if id == 245 {
			j = i + 1
		}
		if j < 0 || j >= len(sceneLayers) {
			return
		}
		sceneLayers[i], sceneLayers[j] = sceneLayers[j], sceneLayers[i]
		i = j
	case 246:
		if i < 0 {
			return
		}
		sceneLayers[i].Visible = checked(sceneVisible)
	case 247:
		if i < 0 {
			return
		}
		var v [5]int
		for j, c := range sceneEdits {
			f, e := strconv.ParseFloat(strings.TrimSpace(readEdit(c)), 64)
			if e != nil || f < 0 || f > 100 || f != f {
				message("Enter percentages from 0 to 100.")
				return
			}
			if j < 4 {
				v[j] = int(f*10 + .5)
			} else {
				v[j] = int(f + .5)
			}
		}
		if v[2] < 10 || v[3] < 10 {
			message("Width and height must be at least 1%.")
			return
		}
		sceneLayers[i].Rect = normalizeLayer(LayerRect{v[0], v[1], v[2], v[3]})
		sceneLayers[i].Opacity = v[4]
	default:
		return
	}
	publishScene()
	saveScene()
	redrawScene(i)
}

// Each window layer has its own capture worker. Slow PrintWindow calls or
// filters never block the base webcam reader or the scene compositor.
type layerCapture struct {
	target   captureWindow
	config   atomic.Pointer[renderLayer]
	cancel   context.CancelFunc
	done     chan struct{}
	latest   *latestVideo
	pixels   []byte
	w, h     int
	seq      uint64
	stopping bool
}
type sceneRenderer struct {
	ctx      context.Context
	captures map[int]*layerCapture
}

func (s *sceneRenderer) close() {
	for _, c := range s.captures {
		c.cancel()
	}
}
func startLayerCapture(ctx context.Context, l renderLayer, w, h, fps int) *layerCapture {
	ctx, cancel := context.WithCancel(ctx)
	c := &layerCapture{target: l.Target, cancel: cancel, done: make(chan struct{}), w: w, h: h, latest: newLatestVideo(w * h * 4), pixels: make([]byte, w*h*4)}
	c.config.Store(&l)
	go func() {
		defer close(c.done)
		defer c.latest.invalidate()
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		// Reuse a working buffer bound to the GDI capture closure, and swap a
		// separate publishing buffer with the mailbox. All buffers are bounded.
		raw := make([]byte, w*h*4)
		b, alpha := raw[:w*h*3], raw[w*h*3:]
		back := make([]byte, len(raw))
		capture, cleanup, err := newWindowCapture(c.target, w, h, b, alpha)
		if err != nil {
			return
		}
		defer cleanup()
		rate := min(fps, 15)
		tick := time.NewTicker(time.Second / time.Duration(rate))
		defer tick.Stop()
		var pipe *videoPipeline
		var rev uint64
		started := time.Now()
		for {
			if ctx.Err() != nil {
				return
			}
			config := c.config.Load()
			if pipe == nil || rev != config.Revision {
				pipe = newVideoPipeline(config.Filters, rate)
				pipe.budget = 16 << 20
				rev = config.Revision
			}
			at := time.Now()
			if err := capture(); err != nil {
				c.latest.invalidate()
			} else {
				pipe.applyAlpha(b, alpha, w, h, int(time.Since(started)*time.Duration(rate)/time.Second))
				if ctx.Err() != nil {
					return
				}
				copy(back, raw)
				back = c.latest.publish(back, at)
			}
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
		}
	}()
	return c
}
func (s *sceneRenderer) draw(b []byte, w, h, fps, n int) int {
	snap := sceneSnapshot.Load()
	if snap == nil {
		return 0
	}
	if s.captures == nil {
		s.captures = map[int]*layerCapture{}
	}
	live := map[int]bool{}
	errors := 0
	for _, l := range *snap {
		live[l.ID] = true
		c := s.captures[l.ID]
		if c != nil && !c.stopping && c.target == l.Target && c.config.Load().Revision != l.Revision {
			// A failed worker can be restarted by explicitly reconnecting/editing.
			select {
			case <-c.done:
				c.stopping = true
			default:
			}
		}
		if c != nil && (c.target != l.Target || c.stopping) {
			c.stopping = true
			c.cancel()
			select {
			case <-c.done:
				delete(s.captures, l.ID)
				c = nil
			default:
				errors++
				continue
			}
		}
		if c == nil {
			cw, ch := min(w, 960), max(1, h*min(w, 960)/w)
			c = startLayerCapture(s.ctx, l, cw, ch, fps)
			s.captures[l.ID] = c
		}
		if cfg := c.config.Load(); cfg.Revision != l.Revision {
			copy := l
			c.config.Store(&copy)
		}
		// Do not display a closed/reused HWND or a stale capture. A stalled
		// overlay disappears rather than delaying the webcam or exposing desktop.
		if windowPID(l.Target.hwnd) != l.Target.pid {
			errors++
			continue
		}
		seq, at, ok := c.latest.read(c.pixels, c.seq)
		c.seq = seq
		if !ok || time.Since(at) > time.Second {
			errors++
			continue
		}
		blendLayer(b, w, h, c.pixels[:c.w*c.h*3], c.pixels[c.w*c.h*3:], c.w, c.h, l.Rect, l.Opacity)
	}
	for id, c := range s.captures {
		if !live[id] {
			c.stopping = true
			c.cancel()
			select {
			case <-c.done:
				delete(s.captures, id)
			default:
			}
		}
	}
	return errors
}

// Drag the selected layer or choose the topmost visible layer under the mouse.
var dragLayer = -1
var dragStartX, dragStartY int
var dragOriginal LayerRect
var dragResize bool

func previewBounds(h uintptr) (x, y, w, ht int) {
	var r winRect
	user.NewProc("GetClientRect").Call(h, uintptr(unsafe.Pointer(&r)))
	f := previewFrame.Load()
	if f == nil {
		return 0, 0, 0, 0
	}
	w, ht = int(r.right), int(r.bottom)
	if w*f.h > ht*f.w {
		w = ht * f.w / f.h
	} else {
		ht = w * f.h / f.w
	}
	return (int(r.right) - w) / 2, (int(r.bottom) - ht) / 2, w, ht
}
func sceneMouse(h uintptr, m uint32, l uintptr) bool {
	x, y, w, ht := previewBounds(h)
	if w <= 0 || ht <= 0 {
		return false
	}
	mx, my := int(int16(l&0xffff)), int(int16((l>>16)&0xffff))
	px, py := (mx-x)*1000/w, (my-y)*1000/ht
	switch m {
	case 0x201: // down
		hit := -1
		resize := false
		if editingLayer >= 0 && editingLayer < len(sceneLayers) {
			r := sceneLayers[editingLayer].Rect
			if sceneLayers[editingLayer].Visible && absInt(mx-(x+(r.X+r.W)*w/1000)) <= 9 && absInt(my-(y+(r.Y+r.H)*ht/1000)) <= 9 {
				hit = editingLayer
				resize = true
			}
		}
		if hit < 0 {
			for i := len(sceneLayers) - 1; i >= 0; i-- {
				a := sceneLayers[i]
				r := a.Rect
				if a.Visible && a.target.hwnd != 0 && px >= r.X && px <= r.X+r.W && py >= r.Y && py <= r.Y+r.H {
					hit = i
					break
				}
			}
		}
		if hit < 0 {
			return true
		}
		sm(sceneList, 0x186, uintptr(hit+1), 0)
		selectSceneLayer(hit)
		dragLayer = hit
		dragStartX, dragStartY = px, py
		dragOriginal = sceneLayers[hit].Rect
		dragResize = resize
		user.NewProc("SetCapture").Call(h)
		return true
	case 0x200:
		if dragLayer < 0 || dragLayer >= len(sceneLayers) {
			return false
		}
		r := dragOriginal
		dx, dy := px-dragStartX, py-dragStartY
		if dragResize {
			r.W = sceneClamp(r.W+dx, 10, 1000-r.X)
			r.H = sceneClamp(r.H+dy, 10, 1000-r.Y)
		} else {
			r.X += dx
			r.Y += dy
		}
		sceneLayers[dragLayer].Rect = normalizeLayer(r)
		publishScene()
		showSceneProperties()
		user.NewProc("InvalidateRect").Call(h, 0, 0)
		return true
	case 0x202, 0x215:
		if dragLayer >= 0 {
			dragLayer = -1
			user.NewProc("ReleaseCapture").Call()
			saveScene()
			return true
		}
	}
	return false
}
func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
func drawSceneOutline(dc, h uintptr) {
	if editingLayer < 0 || editingLayer >= len(sceneLayers) {
		return
	}
	l := sceneLayers[editingLayer]
	if !l.Visible {
		return
	}
	x, y, w, ht := previewBounds(h)
	if w <= 0 {
		return
	}
	r := l.Rect
	left, top, right, bottom := x+r.X*w/1000, y+r.Y*ht/1000, x+(r.X+r.W)*w/1000, y+(r.Y+r.H)*ht/1000
	pen, _, _ := gdi.NewProc("CreatePen").Call(0, 2, 0x0000ffff)
	if pen == 0 {
		return
	}
	old, _, _ := gdi.NewProc("SelectObject").Call(dc, pen)
	brush, _, _ := gdi.NewProc("GetStockObject").Call(5)
	ob, _, _ := gdi.NewProc("SelectObject").Call(dc, brush)
	gdi.NewProc("Rectangle").Call(dc, uintptr(left), uintptr(top), uintptr(right), uintptr(bottom))
	gdi.NewProc("Rectangle").Call(dc, uintptr(right-5), uintptr(bottom-5), uintptr(right+5), uintptr(bottom+5))
	gdi.NewProc("SelectObject").Call(dc, ob)
	gdi.NewProc("SelectObject").Call(dc, old)
	gdi.NewProc("DeleteObject").Call(pen)
}
