//go:build windows

package main

import (
	"fmt"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

var iidSessionManager2 = guid{0x77aa99a0, 0x1bd6, 0x484f, [8]byte{0x8b, 0xc7, 0x2c, 0x65, 0x4c, 0x9a, 0x9b, 0x6f}}
var iidSessionControl2 = guid{0xbfb7ff88, 0x7239, 0x4fc9, [8]byte{0x8f, 0xa2, 0x07, 0xc9, 0x50, 0xbe, 0x9c, 0x6d}}
var iidCompletion = guid{0x41d949ab, 0x9862, 0x444a, [8]byte{0x80, 0xf6, 0xc2, 0x61, 0x33, 0x4d, 0xa5, 0xeb}}
var iidAgile = guid{0x94ea2b94, 0xe9cc, 0x49e0, [8]byte{0xc0, 0xff, 0xee, 0x64, 0xca, 0x8f, 0x5b, 0x90}}
var iidUnknown = guid{0, 0, 0, [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
var activateAsync = syscall.NewLazyDLL("mmdevapi.dll").NewProc("ActivateAudioInterfaceAsync")
var coAlloc = ole.NewProc("CoTaskMemAlloc")

// Find sessions on physical playback endpoints; never enumerate the cable.
func discoverApps() ([]AppTarget, error) {
	ds, err := devices(0)
	if err != nil {
		return nil, err
	}
	e, err := enumerator()
	if err != nil {
		return nil, err
	}
	defer release(e)
	candidates := map[uint32]string{}
	self := uint32(syscall.Getpid())
	for _, d := range ds {
		if d.Cable {
			continue
		}
		var dev, mgr, enum uintptr
		if failed(method(e, 5, uintptr(unsafe.Pointer(utf(d.ID))), uintptr(unsafe.Pointer(&dev)))) {
			continue
		}
		r := method(dev, 3, uintptr(unsafe.Pointer(&iidSessionManager2)), 23, 0, uintptr(unsafe.Pointer(&mgr)))
		release(dev)
		if failed(r) {
			continue
		}
		r = method(mgr, 5, uintptr(unsafe.Pointer(&enum)))
		release(mgr)
		if failed(r) {
			continue
		}
		var count int32
		if !failed(method(enum, 3, uintptr(unsafe.Pointer(&count)))) {
			for i := int32(0); i < count; i++ {
				var s, c uintptr
				if failed(method(enum, 4, uintptr(i), uintptr(unsafe.Pointer(&s)))) {
					continue
				}
				r = method(s, 0, uintptr(unsafe.Pointer(&iidSessionControl2)), uintptr(unsafe.Pointer(&c)))
				release(s)
				if failed(r) {
					continue
				}
				var pid, state uint32
				r = method(c, 14, uintptr(unsafe.Pointer(&pid)))
				stateResult := method(c, 3, uintptr(unsafe.Pointer(&state)))
				release(c)
				if failed(r) || failed(stateResult) || state == 2 || pid == 0 || pid == self {
					continue
				}
				candidates[pid] = ""
			}
		}
		release(enum)
	}
	// Snapshot resolves executable names and prevents double capture of parent/child sessions.
	snap, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer syscall.CloseHandle(snap)
	type proc struct {
		name   string
		parent uint32
	}
	procs := map[uint32]proc{}
	var p syscall.ProcessEntry32
	p.Size = uint32(unsafe.Sizeof(p))
	if syscall.Process32First(snap, &p) == nil {
		for {
			procs[p.ProcessID] = proc{strings.ToLower(filepath.Base(syscall.UTF16ToString(p.ExeFile[:]))), p.ParentProcessID}
			if syscall.Process32Next(snap, &p) != nil {
				break
			}
		}
	}
	for pid := range candidates {
		if p, ok := procs[pid]; ok && p.name != "" {
			candidates[pid] = p.name
		} else {
			delete(candidates, pid)
		}
	}
	// Group same executable descendants under the highest same-name ancestor.
	// Do not widen to unrelated launchers or system processes.
	roots := map[uint32]string{}
	for pid, name := range candidates {
		root := pid
		cur := pid
		for depth := 0; depth < 64; depth++ {
			p, ok := procs[cur]
			if !ok || p.parent == 0 || p.parent == cur {
				break
			}
			parent, ok := procs[p.parent]
			if !ok || parent.name != name {
				break
			}
			root = p.parent
			cur = p.parent
		}
		if root != self {
			roots[root] = name
		}
	}
	out := make([]AppTarget, 0, len(roots))
	for pid, name := range roots {
		out = append(out, AppTarget{pid, name})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name == out[j].Name {
			return out[i].PID < out[j].PID
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

type activationResult struct {
	client uintptr
	err    error
}
type completionState struct {
	refs      atomic.Int32
	mu        sync.Mutex
	abandoned bool
	result    chan activationResult
}

var handlers sync.Map
var completionVT = [4]uintptr{syscall.NewCallback(completionQuery), syscall.NewCallback(completionAdd), syscall.NewCallback(completionRelease), syscall.NewCallback(completionDone)}

func completionQuery(self, piid, out uintptr) uintptr {
	if out == 0 {
		return 0x80004003
	}
	*(*uintptr)(unsafe.Pointer(out)) = 0
	if piid == 0 {
		return 0x80004003
	}
	id := *(*guid)(unsafe.Pointer(piid))
	if id != iidUnknown && id != iidAgile && id != iidCompletion {
		return 0x80004002
	}
	*(*uintptr)(unsafe.Pointer(out)) = self
	completionAdd(self)
	return 0
}
func completionAdd(self uintptr) uintptr {
	if x, ok := handlers.Load(self); ok {
		return uintptr(x.(*completionState).refs.Add(1))
	}
	return 0
}
func completionRelease(self uintptr) uintptr {
	if x, ok := handlers.Load(self); ok {
		n := x.(*completionState).refs.Add(-1)
		if n == 0 {
			handlers.Delete(self)
			coFree.Call(self)
		}
		return uintptr(n)
	}
	return 0
}
func completionDone(self, op uintptr) uintptr {
	x, ok := handlers.Load(self)
	if !ok {
		return 0x80004005
	}
	st := x.(*completionState)
	var result uint32
	var client uintptr
	h := method(op, 3, uintptr(unsafe.Pointer(&result)), uintptr(unsafe.Pointer(&client)))
	err := hr(h, "Get activation result")
	if err == nil {
		err = hr(uintptr(result), "Activate process audio")
	}
	if err == nil {
		var audioClient uintptr
		err = hr(method(client, 0, uintptr(unsafe.Pointer(&iidClient)), uintptr(unsafe.Pointer(&audioClient))), "Query process audio client")
		release(client)
		client = audioClient
	}
	if err != nil {
		release(client)
		client = 0
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.abandoned {
		release(client)
	} else {
		st.result <- activationResult{client, err}
	}
	return 0
}
func activateProcess(pid uint32) (uintptr, error) {
	if err := activateAsync.Find(); err != nil {
		return 0, fmt.Errorf("Process audio is not supported on this Windows version")
	}
	// Native COM callback object; lifetime follows its reference count.
	obj, _, _ := coAlloc.Call(48)
	if obj == 0 {
		return 0, fmt.Errorf("Could not allocate activation handler")
	}
	*(*uintptr)(unsafe.Pointer(obj)) = uintptr(unsafe.Pointer(&completionVT[0]))
	st := &completionState{result: make(chan activationResult, 1)}
	st.refs.Store(1)
	handlers.Store(obj, st)
	defer completionRelease(obj)
	// PROPVARIANT VT_BLOB: 8-byte header, ULONG size, alignment padding, pointer.
	// Keep the activation blob in native memory owned by the handler, including on timeout.
	*(*[3]uint32)(unsafe.Pointer(obj + 32)) = [3]uint32{1, pid, 0}
	*(*[3]uint64)(unsafe.Pointer(obj + 8)) = [3]uint64{65, 12, uint64(obj + 32)}
	var op uintptr
	h, _, _ := activateAsync.Call(uintptr(unsafe.Pointer(utf(`VAD\Process_Loopback`))), uintptr(unsafe.Pointer(&iidClient)), obj+8, obj, uintptr(unsafe.Pointer(&op)))
	if err := hr(h, "Process loopback activation"); err != nil {
		return 0, err
	}
	defer release(op)
	select {
	case res := <-st.result:
		return res.client, res.err
	case <-time.After(5 * time.Second):
		st.mu.Lock()
		st.abandoned = true
		select {
		case res := <-st.result:
			release(res.client)
		default:
		}
		st.mu.Unlock()
		return 0, fmt.Errorf("Process audio activation timed out")
	}
}
func openProcess(pid uint32) (s *stream, event uintptr, err error) {
	s = &stream{}
	defer func() {
		if err != nil {
			s.close()
			if event != 0 {
				syscall.CloseHandle(syscall.Handle(event))
			}
			event = 0
		}
	}()
	s.client, err = activateProcess(pid)
	if err != nil {
		return
	}
	// The virtual process client does not implement GetMixFormat. Use explicit PCM stereo.
	wf := [18]byte{1, 0, 2, 0, 0x44, 0xac, 0, 0, 0x10, 0xb1, 2, 0, 4, 0, 16, 0, 0, 0}
	s.f = format{rate: 44100, channels: 2, bits: 16, valid: 16, align: 4}
	err = hr(method(s.client, 3, 0, 0x20000|0x40000|0x80000000, 0, 0, uintptr(unsafe.Pointer(&wf[0])), 0), "Initialize process capture")
	if err != nil {
		return
	}
	event, _, _ = kernel.NewProc("CreateEventW").Call(0, 0, 0, 0)
	if event == 0 {
		err = fmt.Errorf("Could not create process audio event")
		return
	}
	err = hr(method(s.client, 13, event), "Set process capture event")
	if err != nil {
		return
	}
	err = hr(method(s.client, 14, uintptr(unsafe.Pointer(&iidCapture)), uintptr(unsafe.Pointer(&s.service))), "Open process capture service")
	return
}

type appWorker struct {
	target AppTarget
	mu     sync.Mutex
	cap    *captureState
	stop   chan struct{}
	done   chan struct{}
	status string
	peak   float32
}

func newAppWorker(t AppTarget, rate int) *appWorker {
	w := &appWorker{target: t, stop: make(chan struct{}), done: make(chan struct{}), status: "Opening…"}
	go w.run(rate)
	return w
}
func (w *appWorker) setStatus(s string) { w.mu.Lock(); w.status = s; w.mu.Unlock() }
func (w *appWorker) run(rate int) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(w.done)
	h, _, _ := coInit.Call(0, 0)
	if failed(h) {
		w.setStatus("COM initialization failed")
		return
	}
	defer coUninit.Call()
	s, event, err := openProcess(w.target.PID)
	if err != nil {
		w.setStatus(err.Error())
		return
	}
	defer syscall.CloseHandle(syscall.Handle(event))
	defer s.close()
	if err = s.start(); err != nil {
		w.setStatus(err.Error())
		return
	}
	c := &captureState{s: s}
	w.mu.Lock()
	w.cap = c
	w.status = "Capturing"
	w.mu.Unlock()
	defer func() { w.mu.Lock(); w.cap = nil; w.peak = 0; w.mu.Unlock() }()
	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-w.stop:
			return
		case <-tick.C:
		}
		w.mu.Lock()
		err = c.collect(rate)
		w.mu.Unlock()
		if err != nil {
			w.setStatus(err.Error())
			return
		}
	}
}
func (w *appWorker) take(n, rate int, buf []frame, opt Channel) {
	w.mu.Lock()
	defer w.mu.Unlock()
	clear(buf[:n])
	if w.cap != nil {
		w.cap.take(n, buf, rate, opt)
	}
	w.peak = 0
	for _, x := range buf[:n] {
		w.peak = max(w.peak, abs(x.L), abs(x.R))
	}
}
