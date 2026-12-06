//go:build windows

package main

import (
	"encoding/binary"
	"fmt"
	"syscall"
	"time"
	"unsafe"
)

// Transport for the original Unity Capture filter registered as VirtualBlend Camera (device zero).
// See https://github.com/schellingb/UnityCapture/blob/master/Source/shared.inl.
// This sender does not register a camera or create the consumer's frame mapping.
const unityHeaderSize = 32
const unityMaxBytes = 3840 * 2160 * 8

type unitySender struct {
	guard, mutex, want, sent, mapping, view uintptr
	pixels                                  []byte
	lastRequest                             time.Time
	nextOpen                                time.Time
}

func unityCloseHandle(h uintptr) {
	if h != 0 {
		kernel.NewProc("CloseHandle").Call(h)
	}
}
func newUnitySender(w, h int) (*unitySender, error) {
	// Avoid two VirtualBlend instances publishing to device zero.
	n := syscall.StringToUTF16Ptr("Local\\VirtualBlend_Camera_Sender")
	guard, _, e := kernel.NewProc("CreateMutexW").Call(0, 0, uintptr(unsafe.Pointer(n)))
	if guard == 0 {
		return nil, fmt.Errorf("Cannot open sender lock: %v", e)
	}
	if e == syscall.Errno(183) {
		unityCloseHandle(guard)
		return nil, fmt.Errorf("Another VirtualBlend camera is running")
	}
	return &unitySender{guard: guard, pixels: make([]byte, w*h*4)}, nil
}
func (s *unitySender) releaseTransport() {
	if s.view != 0 {
		kernel.NewProc("UnmapViewOfFile").Call(s.view)
		s.view = 0
	}
	unityCloseHandle(s.mapping)
	s.mapping = 0
	unityCloseHandle(s.sent)
	s.sent = 0
	unityCloseHandle(s.want)
	s.want = 0
	unityCloseHandle(s.mutex)
	s.mutex = 0
}
func unityWait(h uintptr, ms uintptr) bool {
	r, _, _ := kernel.NewProc("WaitForSingleObject").Call(h, ms)
	return r == 0 || r == 0x80
}
func (s *unitySender) connect() bool {
	if s.view != 0 {
		return true
	}
	// The receiver creates the mutex first. Keep the want event alive while the
	// receiver completes its handshake, then open its sent event and mapping.
	if s.mutex == 0 {
		s.mutex, _, _ = kernel.NewProc("OpenMutexW").Call(0x100001, 0, pstr("UnityCapture_Mutx"))
		if s.mutex == 0 {
			return false
		}
	}
	if !unityWait(s.mutex, 5) {
		return false
	}
	defer kernel.NewProc("ReleaseMutex").Call(s.mutex)
	if s.want == 0 {
		s.want, _, _ = kernel.NewProc("CreateEventW").Call(0, 0, 0, pstr("UnityCapture_Want"))
		if s.want == 0 {
			return false
		}
	}
	if s.sent == 0 {
		s.sent, _, _ = kernel.NewProc("OpenEventW").Call(2, 0, pstr("UnityCapture_Sent"))
		if s.sent == 0 {
			return false
		}
	}
	if s.mapping == 0 {
		s.mapping, _, _ = kernel.NewProc("OpenFileMappingW").Call(2, 0, pstr("UnityCapture_Data"))
		if s.mapping == 0 {
			return false
		}
	}
	s.view, _, _ = kernel.NewProc("MapViewOfFile").Call(s.mapping, 2, 0, 0, 0)
	return s.view != 0
}
func (s *unitySender) send(b []byte, w, h int) bool {
	if s.view == 0 {
		if time.Now().Before(s.nextOpen) {
			return false
		}
		s.nextOpen = time.Now().Add(50 * time.Millisecond)
		if !s.connect() {
			return false
		}
	}
	unityRGBA(s.pixels, b, w, h)
	if !unityWait(s.mutex, 5) {
		return false
	}
	header := unsafe.Slice((*byte)(unsafe.Pointer(s.view)), unityHeaderSize)
	max := binary.LittleEndian.Uint32(header)
	if max < uint32(len(s.pixels)) || max > unityMaxBytes {
		kernel.NewProc("ReleaseMutex").Call(s.mutex)
		return false
	}
	for i, v := range []uint32{uint32(w), uint32(h), uint32(w), 0, 1, 0, 1000} {
		binary.LittleEndian.PutUint32(header[4+i*4:], v)
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(s.view+unityHeaderSize)), len(s.pixels)), s.pixels)
	kernel.NewProc("ReleaseMutex").Call(s.mutex)
	kernel.NewProc("SetEvent").Call(s.sent)
	if unityWait(s.want, 0) {
		s.lastRequest = time.Now()
	}
	return !s.lastRequest.IsZero() && time.Since(s.lastRequest) < 2*time.Second
}
func (s *unitySender) close() {
	if s.view != 0 && unityWait(s.mutex, 25) {
		header := unsafe.Slice((*byte)(unsafe.Pointer(s.view)), unityHeaderSize)
		binary.LittleEndian.PutUint32(header[4:], 0)
		kernel.NewProc("ReleaseMutex").Call(s.mutex)
		kernel.NewProc("SetEvent").Call(s.sent)
	}
	s.releaseTransport()
	unityCloseHandle(s.guard)
}
