//go:build windows

package main

import (
	"encoding/binary"
	"fmt"
	"syscall"
	"time"
	"unsafe"
)

// Original Unity Capture device zero protocol (Source/shared.inl).
const unityHeaderSize = 32
const unityMaxBytes = 3840 * 2160 * 8

type unitySender struct {
	guard, mutex, want, sent, mapping, view               uintptr
	pixels                                                []byte
	lastRequest, openedAt, attemptAt, nextOpen, lastWrite time.Time
	state                                                 string
	published, requests, resets                           uint64
}

func unityCloseHandle(h uintptr) {
	if h != 0 {
		kernel.NewProc("CloseHandle").Call(h)
	}
}
func newUnitySender(w, h int) (*unitySender, error) {
	guard, _, e := kernel.NewProc("CreateMutexW").Call(0, 0, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Local\\VirtualBlend_Camera_Sender"))))
	if guard == 0 {
		return nil, fmt.Errorf("Cannot open sender lock: %v", e)
	}
	if e == syscall.Errno(183) {
		unityCloseHandle(guard)
		return nil, fmt.Errorf("Another VirtualBlend camera is running")
	}
	return &unitySender{guard: guard, pixels: make([]byte, w*h*4), state: "Waiting for receiver"}, nil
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
	s.lastRequest = time.Time{}
	s.openedAt = time.Time{}
	s.attemptAt = time.Time{}
	s.lastWrite = time.Time{}
}
func unityWait(h, ms uintptr) bool {
	r, _, _ := kernel.NewProc("WaitForSingleObject").Call(h, ms)
	return r == 0 || r == 0x80
}
func (s *unitySender) reset(reason string, now time.Time) {
	s.releaseTransport()
	s.resets++
	s.state = reason
	s.nextOpen = now.Add(100 * time.Millisecond)
}
func (s *unitySender) connect(now time.Time) bool {
	if s.view != 0 {
		return true
	}
	if now.Before(s.nextOpen) {
		return false
	}
	s.nextOpen = now.Add(50 * time.Millisecond)
	if !s.attemptAt.IsZero() && now.Sub(s.attemptAt) > 3*time.Second {
		s.reset("Retrying incomplete handshake", now)
		return false
	}
	// The receiver creates the mutex. Retain the want event during handshake.
	if s.mutex == 0 {
		var e error
		s.mutex, _, e = kernel.NewProc("OpenMutexW").Call(0x100001, 0, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("UnityCapture_Mutx"))))
		if s.mutex == 0 {
			s.state = fmt.Sprintf("Receiver mutex: %v", e)
			return false
		}
		s.attemptAt = now
	}
	if !unityWait(s.mutex, 5) {
		s.state = "Waiting for receiver mutex"
		return false
	}
	defer kernel.NewProc("ReleaseMutex").Call(s.mutex)
	if s.want == 0 {
		var e error
		s.want, _, e = kernel.NewProc("CreateEventW").Call(0, 0, 0, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("UnityCapture_Want"))))
		if s.want == 0 {
			s.state = fmt.Sprintf("Want event: %v", e)
			return false
		}
	}
	if s.sent == 0 {
		var e error
		s.sent, _, e = kernel.NewProc("OpenEventW").Call(2, 0, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("UnityCapture_Sent"))))
		if s.sent == 0 {
			s.state = fmt.Sprintf("Waiting for sent event: %v", e)
			return false
		}
	}
	if s.mapping == 0 {
		var e error
		s.mapping, _, e = kernel.NewProc("OpenFileMappingW").Call(2, 0, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("UnityCapture_Data"))))
		if s.mapping == 0 {
			s.state = fmt.Sprintf("Waiting for frame mapping: %v", e)
			return false
		}
	}
	var e error
	s.view, _, e = kernel.NewProc("MapViewOfFile").Call(s.mapping, 2, 0, 0, unityHeaderSize+uintptr(len(s.pixels)))
	if s.view == 0 {
		s.state = fmt.Sprintf("Map frame buffer: %v", e)
		return false
	}
	s.openedAt = now
	s.state = "Mapped; waiting for requests"
	return true
}

// Returns true only if a frame was written and the sent event signaled.
func (s *unitySender) send(b []byte, w, h int) bool {
	now := time.Now()
	if !s.connect(now) {
		return false
	}
	// Poll requests before considering an idle reconnect. A consumer can reopen
	// at any time. Never hold a mutex while releasing its handles.
	if unityWait(s.want, 0) {
		s.lastRequest = now
		s.requests++
	}
	last := s.lastRequest
	if last.IsZero() {
		last = s.openedAt
	}
	if now.Sub(last) > 3*time.Second {
		s.reset("Receiver idle; reconnecting", now)
		return false
	}
	unityRGBA(s.pixels, b, w, h)
	if !unityWait(s.mutex, 5) {
		s.state = "Frame mutex busy; skipping"
		lastWrite := s.lastWrite
		if lastWrite.IsZero() {
			lastWrite = s.openedAt
		}
		if now.Sub(lastWrite) > 3*time.Second {
			s.reset("Frame mutex stalled; reconnecting", now)
		}
		return false
	}
	header := unsafe.Slice((*byte)(unsafe.Pointer(s.view)), unityHeaderSize)
	max := binary.LittleEndian.Uint32(header)
	if max < uint32(len(s.pixels)) || max > unityMaxBytes {
		kernel.NewProc("ReleaseMutex").Call(s.mutex)
		s.reset(fmt.Sprintf("Invalid receiver capacity: %d bytes; reconnecting", max), now)
		return false
	}
	for i, v := range []uint32{uint32(w), uint32(h), uint32(w), 0, 1, 0, 1000} {
		binary.LittleEndian.PutUint32(header[4+i*4:], v)
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(s.view+unityHeaderSize)), len(s.pixels)), s.pixels)
	released, _, e := kernel.NewProc("ReleaseMutex").Call(s.mutex)
	if released == 0 {
		s.reset(fmt.Sprintf("Release mutex: %v", e), now)
		return false
	}
	signaled, _, e := kernel.NewProc("SetEvent").Call(s.sent)
	if signaled == 0 {
		s.reset(fmt.Sprintf("Signal frame: %v", e), now)
		return false
	}
	s.published++
	s.lastWrite = time.Now()
	if unityWait(s.want, 0) {
		s.lastRequest = time.Now()
		s.requests++
	}
	s.state = "Frames sent; waiting for receiver requests"
	if !s.lastRequest.IsZero() && now.Sub(s.lastRequest) < 2*time.Second {
		s.state = "Receiver requesting frames"
	}
	return true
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
