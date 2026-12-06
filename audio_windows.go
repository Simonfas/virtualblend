//go:build windows

package main

import (
	"fmt"
	"math"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

type guid struct {
	A    uint32
	B, C uint16
	D    [8]byte
}

var clsEnumerator = guid{0xbcde0395, 0xe52f, 0x467c, [8]byte{0x8e, 0x3d, 0xc4, 0x57, 0x92, 0x91, 0x69, 0x2e}}
var iidEnumerator = guid{0xa95664d2, 0x9614, 0x4f35, [8]byte{0xa7, 0x46, 0xde, 0x8d, 0xb6, 0x36, 0x17, 0xe6}}
var iidClient = guid{0x1cb9ad4c, 0xdbfa, 0x4c32, [8]byte{0xb1, 0x78, 0xc2, 0xf5, 0x68, 0xa7, 0x03, 0xb2}}
var iidCapture = guid{0xc8adbd64, 0xe71e, 0x48a0, [8]byte{0xa4, 0xde, 0x18, 0x5c, 0x39, 0x5c, 0xd3, 0x17}}
var iidRender = guid{0xf294acfc, 0x3146, 0x4483, [8]byte{0xa7, 0xbf, 0xad, 0xdc, 0xa7, 0xc2, 0x60, 0xe2}}

type propertyKey struct {
	F  guid
	ID uint32
}

var friendly = propertyKey{guid{0xa45c254e, 0xdf1c, 0x4efd, [8]byte{0x80, 0x20, 0x67, 0xd1, 0x46, 0xa8, 0x50, 0xe0}}, 14}
var adapterName = propertyKey{guid{0x026e516e, 0xb814, 0x414b, [8]byte{0x83, 0xcd, 0x85, 0x6d, 0x6f, 0xef, 0x48, 0x22}}, 2}
var ole = syscall.NewLazyDLL("ole32.dll")
var coInit = ole.NewProc("CoInitializeEx")
var coUninit = ole.NewProc("CoUninitialize")
var coCreate = ole.NewProc("CoCreateInstance")
var coFree = ole.NewProc("CoTaskMemFree")
var propClear = ole.NewProc("PropVariantClear")

func utf(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }
func wide(p uintptr) string {
	if p == 0 {
		return ""
	}
	u := (*[32768]uint16)(unsafe.Pointer(p))
	n := 0
	for n < len(u) && u[n] != 0 {
		n++
	}
	return syscall.UTF16ToString(u[:n])
}

//go:uintptrescapes
func method(p uintptr, n int, a ...uintptr) uintptr {
	v := *(*uintptr)(unsafe.Pointer(p))
	f := *(*uintptr)(unsafe.Pointer(v + uintptr(n)*unsafe.Sizeof(p)))
	args := append([]uintptr{p}, a...)
	r, _, _ := syscall.SyscallN(f, args...)
	return r
}
func failed(h uintptr) bool { return int32(h) < 0 }
func hr(h uintptr, what string) error {
	if failed(h) {
		return fmt.Errorf("%s (0x%08X)", what, uint32(h))
	}
	return nil
}
func release(p uintptr) {
	if p != 0 {
		method(p, 2)
	}
}
func enumerator() (uintptr, error) {
	var p uintptr
	r, _, _ := coCreate.Call(uintptr(unsafe.Pointer(&clsEnumerator)), 0, 23, uintptr(unsafe.Pointer(&iidEnumerator)), uintptr(unsafe.Pointer(&p)))
	return p, hr(r, "Could not open Windows audio system")
}
func property(d uintptr, k *propertyKey) string {
	var s uintptr
	if failed(method(d, 4, 0, uintptr(unsafe.Pointer(&s)))) {
		return ""
	}
	defer release(s)
	var v [3]uint64
	if failed(method(s, 5, uintptr(unsafe.Pointer(k)), uintptr(unsafe.Pointer(&v)))) {
		return ""
	}
	defer func() { propClear.Call(uintptr(unsafe.Pointer(&v))) }()
	if uint16(v[0]) != 31 {
		return ""
	}
	return wide(uintptr(v[1]))
}

type Device struct {
	ID, Name string
	Cable    bool
}

func devices(flow uintptr) ([]Device, error) {
	e, err := enumerator()
	if err != nil {
		return nil, err
	}
	defer release(e)
	var c uintptr
	if err = hr(method(e, 3, flow, 1, uintptr(unsafe.Pointer(&c))), "Device list"); err != nil {
		return nil, err
	}
	defer release(c)
	var n uint32
	if err = hr(method(c, 3, uintptr(unsafe.Pointer(&n))), "Device count"); err != nil {
		return nil, err
	}
	out := []Device{}
	for i := uint32(0); i < n; i++ {
		var d, p uintptr
		if failed(method(c, 4, uintptr(i), uintptr(unsafe.Pointer(&d)))) {
			continue
		}
		if !failed(method(d, 5, uintptr(unsafe.Pointer(&p)))) {
			name := property(d, &friendly)
			adapter := property(d, &adapterName)
			id := wide(p)
			coFree.Call(p)
			if name == "" {
				name = id
			}
			out = append(out, Device{id, name, isVBCable(name, adapter)})
		}
		release(d)
	}
	return out, nil
}
func defaultID(flow uintptr) string {
	e, err := enumerator()
	if err != nil {
		return ""
	}
	defer release(e)
	var d, p uintptr
	if failed(method(e, 4, flow, 1, uintptr(unsafe.Pointer(&d)))) {
		return ""
	}
	defer release(d)
	if failed(method(d, 5, uintptr(unsafe.Pointer(&p)))) {
		return ""
	}
	defer coFree.Call(p)
	return wide(p)
}

type format struct {
	rate, channels, bits, valid, align int
	floating                           bool
}

func parseFormat(p uintptr) (format, error) {
	b := unsafe.Slice((*byte)(unsafe.Pointer(p)), 18)
	u16 := func(i int) int { return int(b[i]) | int(b[i+1])<<8 }
	u32 := func(i int) int { return u16(i) | u16(i+2)<<16 }
	tag := u16(0)
	f := format{u32(4), u16(2), u16(14), u16(14), u16(12), tag == 3}
	if tag == 65534 && u16(16) >= 22 {
		b = unsafe.Slice((*byte)(unsafe.Pointer(p)), 40)
		f.valid = u16(18)
		tag = u16(24)
		f.floating = tag == 3
	}
	if f.valid == 0 {
		f.valid = f.bits
	}
	if f.rate < 8000 || f.rate > 384000 || f.channels < 1 || f.channels > 32 || f.align < f.channels*f.bits/8 || f.valid > f.bits || f.valid < 1 || !(tag == 1 && (f.bits == 16 || f.bits == 24 || f.bits == 32) || tag == 3 && f.bits == 32) {
		return f, fmt.Errorf("Unsupported audio format: %d Hz, %d channels, %d bit (tag %d)", f.rate, f.channels, f.bits, tag)
	}
	return f, nil
}

type stream struct {
	client, service uintptr
	f               format
	capacity        uint32
	started         bool
}

func openStream(e uintptr, id string, capture, loop bool) (s *stream, err error) {
	s = &stream{}
	defer func() {
		if err != nil {
			s.close()
		}
	}()
	var d uintptr
	if err = hr(method(e, 5, uintptr(unsafe.Pointer(utf(id))), uintptr(unsafe.Pointer(&d))), "Open audio device"); err != nil {
		return
	}
	defer release(d)
	if err = hr(method(d, 3, uintptr(unsafe.Pointer(&iidClient)), 23, 0, uintptr(unsafe.Pointer(&s.client))), "Open WASAPI"); err != nil {
		return
	}
	var p uintptr
	if err = hr(method(s.client, 8, uintptr(unsafe.Pointer(&p))), "Read audio format"); err != nil {
		return
	}
	defer coFree.Call(p)
	s.f, err = parseFormat(p)
	if err != nil {
		return
	}
	var flags uintptr
	if loop {
		flags = 0x20000
	}
	if err = hr(method(s.client, 3, 0, flags, 1000000, 0, p, 0), "Initialize audio stream"); err != nil {
		return
	}
	if err = hr(method(s.client, 4, uintptr(unsafe.Pointer(&s.capacity))), "Read buffer"); err != nil {
		return
	}
	iid := &iidRender
	if capture {
		iid = &iidCapture
	}
	err = hr(method(s.client, 14, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&s.service))), "Open audio service")
	return
}
func (s *stream) start() error {
	err := hr(method(s.client, 10), "Start audio")
	s.started = err == nil
	return err
}
func (s *stream) close() {
	if s == nil {
		return
	}
	if s.started {
		method(s.client, 11)
	}
	release(s.service)
	release(s.client)
	s.service = 0
	s.client = 0
}
func (f format) decode(b []byte) float32 {
	if f.floating {
		return sanitize(math.Float32frombits(uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24))
	}
	var v int32
	switch f.bits {
	case 16:
		v = int32(int16(uint16(b[0]) | uint16(b[1])<<8))
	case 24:
		v = int32(uint32(b[0])<<8|uint32(b[1])<<16|uint32(b[2])<<24) >> 8
	case 32:
		v = int32(uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24)
	}
	return float32(float64(v) / math.Ldexp(1, f.bits-1))
}
func (f format) encode(b []byte, v float32) {
	v = clip(v)
	var n uint32
	if f.floating {
		n = math.Float32bits(v)
	} else {
		scale := math.Ldexp(1, f.valid-1)
		x := math.Round(float64(v) * scale)
		if x >= scale {
			x = scale - 1
		}
		n = uint32(int64(x) << uint(f.bits-f.valid))
	}
	for i := 0; i < f.bits/8; i++ {
		b[i] = byte(n >> uint(8*i))
	}
}

type captureState struct {
	s       *stream
	q       []frame
	res     resampler
	delay   delayLine
	last    time.Time
	primed  bool
	mic     bool
	noise   *noiseFilter
	limiter peakLimiter
}

func (c *captureState) collect(rate int) error {
	var n uint32
	for j := 0; j < 128; j++ {
		if err := hr(method(c.s.service, 5, uintptr(unsafe.Pointer(&n))), "Read audio packet"); err != nil {
			return err
		}
		if n == 0 {
			break
		}
		var p uintptr
		var frames, flags uint32
		if err := hr(method(c.s.service, 3, uintptr(unsafe.Pointer(&p)), uintptr(unsafe.Pointer(&frames)), uintptr(unsafe.Pointer(&flags)), 0, 0), "Get audio packet"); err != nil {
			return err
		}
		if !c.last.IsZero() && time.Since(c.last) > 150*time.Millisecond {
			c.q = c.q[:0]
			c.res = resampler{}
			c.primed = false
			if err := c.resetNoise(); err != nil {
				method(c.s.service, 4, uintptr(frames))
				return err
			}
		}
		c.last = time.Now()
		f := c.s.f
		var b []byte
		if flags&2 == 0 && p != 0 {
			b = unsafe.Slice((*byte)(unsafe.Pointer(p)), int(frames)*f.align)
		}
		for i := 0; i < int(frames); i++ {
			var x frame
			if len(b) > 0 {
				off := i * f.align
				x.L = f.decode(b[off:])
				x.R = x.L
				if f.channels > 1 {
					x.R = f.decode(b[off+f.bits/8:])
				}
			}
			if c.noise != nil {
				c.q = c.noise.push(c.q, x, f.rate, rate)
			} else {
				c.q = c.res.push(c.q, x, f.rate, rate)
			}
		}
		if err := hr(method(c.s.service, 4, uintptr(frames)), "Release audio packet"); err != nil {
			return err
		}
		limit := rate / 10
		if len(c.q) > limit {
			copy(c.q, c.q[len(c.q)-limit:])
			c.q = c.q[:limit]
		}
	}
	return nil
}
func (c *captureState) take(n int, dst []frame, rate int, opt Channel) {
	if c == nil {
		return
	}
	if !c.last.IsZero() && time.Since(c.last) > 150*time.Millisecond {
		c.q = c.q[:0]
		c.primed = false
	}
	if !c.primed && len(c.q) >= max(n, rate*25/1000) {
		c.primed = true
	}
	avail := 0
	if c.primed {
		avail = min(n, len(c.q))
		if avail < n {
			c.primed = false
		}
	}
	for i := 0; i < n; i++ {
		var x frame
		if i < avail {
			x = c.q[i]
		}
		x = c.delay.apply(x, rate*opt.Delay/1000)
		x = transform(x, opt)
		if c.mic {
			x = c.limiter.apply(x, rate)
		}
		dst[i] = x
	}
	copy(c.q, c.q[avail:])
	c.q = c.q[:len(c.q)-avail]
}

type Engine struct {
	mu         sync.Mutex
	options    [2]Channel
	appOptions map[string]AppOption
	targets    []AppTarget
	appStatus  map[string]string
	appPeaks   map[string]float32
	stop       chan struct{}
	done       chan struct{}
	state      atomic.Int32
	levels     [3]atomic.Uint32
	message    atomic.Value
}

func (e *Engine) update(o [2]Channel) { e.mu.Lock(); e.options = o; e.mu.Unlock() }
func (e *Engine) setApps(targets []AppTarget, options map[string]AppOption) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.targets = append([]AppTarget(nil), targets...)
	e.appOptions = make(map[string]AppOption, len(options))
	for k, v := range options {
		e.appOptions[k] = v
	}
}
func (e *Engine) appInfo(name string) (string, float32) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.appStatus[name], e.appPeaks[name]
}
func (e *Engine) status(s string)       { e.message.Store(s) }
func (e *Engine) peak(i int, v float32) { e.levels[i].Store(math.Float32bits(v)) }
func (e *Engine) start(cfg Config) {
	e.update(cfg.Channels)
	e.stop = make(chan struct{})
	e.done = make(chan struct{})
	e.state.Store(1)
	e.status("Starting audio engine…")
	go e.run(cfg, e.stop, e.done)
}
func (e *Engine) halt() {
	if e.state.Load() != 0 && e.stop != nil {
		select {
		case <-e.stop:
		default:
			close(e.stop)
		}
		e.status("Stopping…")
	}
}
func (e *Engine) run(cfg Config, stop, done chan struct{}) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(done)
	defer func() {
		for i := 0; i < 3; i++ {
			e.peak(i, 0)
		}
		e.state.Store(0)
	}()
	r, _, _ := coInit.Call(0, 0)
	if err := hr(r, "COM"); err != nil {
		e.status(err.Error())
		return
	}
	defer coUninit.Call()
	en, err := enumerator()
	if err != nil {
		e.status(err.Error())
		return
	}
	defer release(en)
	out, err := openStream(en, cfg.Output, false, false)
	if err != nil {
		e.status("Output: " + err.Error())
		return
	}
	defer out.close()
	var src [2]*captureState
	for i, id := range []string{cfg.Mic, cfg.Desktop} {
		if id == "" || (i == 1 && cfg.Mode != modeDesktop) {
			continue
		}
		s, er := openStream(en, id, true, i == 1)
		if er != nil {
			e.status([]string{"Microphone: ", "Desktop audio: "}[i] + er.Error())
			return
		}
		defer s.close()
		src[i] = &captureState{s: s, mic: i == 0}
		if i == 0 {
			defer func(c *captureState) {
				if c.noise != nil {
					c.noise.close()
				}
			}(src[i])
			if er = src[i].configureNoise(cfg.Channels[i].NoiseReduction); er != nil {
				e.status(er.Error())
				return
			}
		}
		if er = s.start(); er != nil {
			e.status(er.Error())
			return
		}
	}
	var initial uintptr
	prefill := min(out.capacity, uint32(out.f.rate*30/1000))
	if prefill > 0 {
		if err = hr(method(out.service, 3, uintptr(prefill), uintptr(unsafe.Pointer(&initial))), "Prepare output"); err != nil {
			e.status(err.Error())
			return
		}
		if err = hr(method(out.service, 4, uintptr(prefill), 2), "Prepare silence"); err != nil {
			e.status(err.Error())
			return
		}
	}
	if err = out.start(); err != nil {
		e.status(err.Error())
		return
	}
	e.state.Store(2)
	e.status("Running — sending audio to VB-CABLE")
	rate := out.f.rate
	target := min(int(out.capacity), rate*40/1000)
	if target < 1 {
		target = 1
	}
	var buf [2][]frame
	for i := range buf {
		buf[i] = make([]frame, target)
	}
	workers := map[uint32]*appWorker{}
	defer func() {
		for _, w := range workers {
			close(w.stop)
		}
		e.mu.Lock()
		e.appStatus = nil
		e.appPeaks = nil
		e.mu.Unlock()
	}()
	var appScratch = make([]frame, target)
	var desktopDelay delayLine
	var lastSync time.Time
	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-stop:
			e.status("Stopped")
			return
		case <-tick.C:
		}
		e.mu.Lock()
		noiseEnabled := e.options[0].NoiseReduction
		e.mu.Unlock()
		if err = src[0].configureNoise(noiseEnabled); err != nil {
			e.status(err.Error())
			return
		}
		for i, c := range src {
			if c != nil {
				if err = c.collect(rate); err != nil {
					e.status([]string{"Microphone: ", "Desktop audio: "}[i] + err.Error())
					return
				}
			}
		}
		if cfg.Mode != modeDesktop && time.Since(lastSync) > 250*time.Millisecond {
			lastSync = time.Now()
			e.mu.Lock()
			targets := append([]AppTarget(nil), e.targets...)
			options := e.appOptions
			e.mu.Unlock()
			wanted := map[uint32]AppTarget{}
			for _, t := range targets {
				if appChannel(cfg.Mode, appOption(options, t.Name)).Enabled {
					wanted[t.PID] = t
				}
			}
			for pid, w := range workers {
				if t, ok := wanted[pid]; !ok || t.Name != w.target.Name {
					close(w.stop)
					delete(workers, pid)
				}
			}
			for pid, t := range wanted {
				if workers[pid] == nil {
					workers[pid] = newAppWorker(t, rate)
				}
			}
		}
		var padding uint32
		if err = hr(method(out.client, 6, uintptr(unsafe.Pointer(&padding))), "Output buffer"); err != nil {
			e.status(err.Error())
			return
		}
		n := target - int(padding)
		if n <= 0 {
			continue
		}
		e.mu.Lock()
		opts := e.options
		appOptions := e.appOptions
		e.mu.Unlock()
		for i := range buf {
			clear(buf[i][:n])
			if i == 1 && cfg.Mode != modeDesktop {
				statuses := map[string]string{}
				peaks := map[string]float32{}
				for _, w := range workers {
					w.take(n, rate, appScratch, appChannel(cfg.Mode, appOption(appOptions, w.target.Name)))
					mixAdd(buf[i][:n], appScratch[:n])
					w.mu.Lock()
					status, peak := w.status, w.peak
					w.mu.Unlock()
					if old := statuses[w.target.Name]; old == "" || status != "Capturing" {
						statuses[w.target.Name] = status
					}
					peaks[w.target.Name] = max(peaks[w.target.Name], peak)
				}
				for j, x := range buf[i][:n] {
					buf[i][j] = transform(desktopDelay.apply(x, rate*opts[i].Delay/1000), opts[i])
				}
				e.mu.Lock()
				e.appStatus = statuses
				e.appPeaks = peaks
				e.mu.Unlock()
			} else {
				src[i].take(n, buf[i], rate, opts[i])
			}
			var p float32
			for _, x := range buf[i][:n] {
				p = max(p, abs(x.L), abs(x.R))
			}
			e.peak(i, p)
		}
		var p uintptr
		if err = hr(method(out.service, 3, uintptr(n), uintptr(unsafe.Pointer(&p))), "Output audio packet"); err != nil {
			e.status(err.Error())
			return
		}
		b := unsafe.Slice((*byte)(unsafe.Pointer(p)), n*out.f.align)
		clear(b)
		f := out.f
		var peak float32
		for i := 0; i < n; i++ {
			l := clip(buf[0][i].L + buf[1][i].L)
			rr := clip(buf[0][i].R + buf[1][i].R)
			peak = max(peak, abs(l), abs(rr))
			off := i * f.align
			if f.channels == 1 {
				f.encode(b[off:], (l+rr)/2)
			} else {
				f.encode(b[off:], l)
				f.encode(b[off+f.bits/8:], rr)
			}
		}
		e.peak(2, peak)
		if err = hr(method(out.service, 4, uintptr(n), 0), "Send output"); err != nil {
			e.status(err.Error())
			return
		}
	}
}
