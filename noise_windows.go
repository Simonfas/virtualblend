//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"
)

type nativeNoise struct {
	dll                   syscall.Handle
	state                 uintptr
	processFrame, destroy uintptr
}

func openRNNoise() (*nativeNoise, error) {
	dir, err := rnnoiseDir()
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, rnnoiseDLL)
	if _, err := os.Stat(path); os.IsNotExist(err) {
		if base, e := os.UserConfigDir(); e == nil {
			old := filepath.Join(base, "OutputMixer", "rnnoise", rnnoiseDLL)
			if _, e := os.Stat(old); e == nil {
				path = old
			}
		}
	}
	// Only load the known absolute path, and search System32 / DLL directory for dependencies.
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, _, e := kernel.NewProc("LoadLibraryExW").Call(uintptr(unsafe.Pointer(name)), 0, 0x100|0x800)
	runtime.KeepAlive(name)
	if h == 0 {
		return nil, fmt.Errorf("RNNoise library unavailable: %v", e)
	}
	n := &nativeNoise{dll: syscall.Handle(h)}
	ok := false
	defer func() {
		if !ok {
			n.close()
		}
	}()
	get := func(name string) (uintptr, error) { return syscall.GetProcAddress(n.dll, name) }
	size, err := get("rnnoise_get_frame_size")
	if err != nil {
		return nil, err
	}
	s, _, _ := syscall.SyscallN(size)
	if s != noiseFrame {
		return nil, fmt.Errorf("Unexpected RNNoise frame size: %d", s)
	}
	create, err := get("rnnoise_create")
	if err != nil {
		return nil, err
	}
	n.destroy, err = get("rnnoise_destroy")
	if err != nil {
		return nil, err
	}
	n.processFrame, err = get("rnnoise_process_frame")
	if err != nil {
		return nil, err
	}
	n.state, _, _ = syscall.SyscallN(create, 0)
	if n.state == 0 {
		return nil, fmt.Errorf("RNNoise model initialization failed")
	}
	ok = true
	return n, nil
}
func (n *nativeNoise) process(out, in *[noiseFrame]float32) {
	// Return value is VAD probability (float); not used by the mixer.
	syscall.SyscallN(n.processFrame, n.state, uintptr(unsafe.Pointer(&out[0])), uintptr(unsafe.Pointer(&in[0])))
	runtime.KeepAlive(in)
	runtime.KeepAlive(out)
}
func (n *nativeNoise) close() {
	if n.state != 0 {
		syscall.SyscallN(n.destroy, n.state)
		n.state = 0
	}
	if n.dll != 0 {
		syscall.FreeLibrary(n.dll)
		n.dll = 0
	}
}
func probeRNNoise() error {
	n, e := openRNNoise()
	if e == nil {
		n.close()
	}
	return e
}
func (c *captureState) configureNoise(enabled bool) error {
	if c == nil || !c.mic || enabled == (c.noise != nil) {
		return nil
	}
	if c.noise != nil {
		c.noise.close()
		c.noise = nil
	}
	c.q = c.q[:0]
	c.res = resampler{}
	c.delay = delayLine{}
	c.primed = false
	c.limiter = peakLimiter{}
	if enabled {
		n, e := openRNNoise()
		if e != nil {
			return e
		}
		c.noise = &noiseFilter{processor: n}
	}
	return nil
}
func (c *captureState) resetNoise() error {
	if c.noise == nil {
		return nil
	}
	c.noise.close()
	c.noise = nil
	n, e := openRNNoise()
	if e != nil {
		return e
	}
	c.noise = &noiseFilter{processor: n}
	return nil
}
