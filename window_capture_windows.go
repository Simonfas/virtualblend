//go:build windows

package main

import (
	"fmt"
	"unsafe"
)

// Capture just the selected HWND. Never substitute a desktop capture on failure.
func newWindowCapture(c captureWindow, w, h int, out []byte, masks ...[]byte) (func() error, func(), error) {
	dc, _, _ := user.NewProc("GetDC").Call(0)
	if dc == 0 {
		return nil, nil, fmt.Errorf("GetDC failed")
	}
	mem, _, _ := gdi.NewProc("CreateCompatibleDC").Call(dc)
	dst, _, _ := gdi.NewProc("CreateCompatibleDC").Call(dc)
	var bm, old, src, srcOld, bits uintptr
	sw, sh := 0, 0
	cleanupSrc := func() {
		if src != 0 {
			gdi.NewProc("SelectObject").Call(mem, srcOld)
			gdi.NewProc("DeleteObject").Call(src)
			src = 0
		}
	}
	cleanup := func() {
		cleanupSrc()
		if bm != 0 {
			gdi.NewProc("SelectObject").Call(dst, old)
			gdi.NewProc("DeleteObject").Call(bm)
		}
		if mem != 0 {
			gdi.NewProc("DeleteDC").Call(mem)
		}
		if dst != 0 {
			gdi.NewProc("DeleteDC").Call(dst)
		}
		user.NewProc("ReleaseDC").Call(0, dc)
	}
	if mem == 0 || dst == 0 {
		cleanup()
		return nil, nil, fmt.Errorf("CreateCompatibleDC failed")
	}
	info := [10]uint32{40, uint32(w), uint32(int32(-h)), 0x00200001}
	bm, _, _ = gdi.NewProc("CreateDIBSection").Call(dc, uintptr(unsafe.Pointer(&info[0])), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bm == 0 || bits == 0 {
		cleanup()
		return nil, nil, fmt.Errorf("CreateDIBSection failed")
	}
	old, _, _ = gdi.NewProc("SelectObject").Call(dst, bm)
	gdi.NewProc("SetStretchBltMode").Call(dst, 4)
	return func() error {
		var alpha []byte
		if len(masks) > 0 {
			alpha = masks[0]
			clear(alpha)
		}
		if windowPID(c.hwnd) != c.pid || c.pid == 0 {
			return fmt.Errorf("Selected window closed")
		}
		v, _, _ := user.NewProc("IsIconic").Call(c.hwnd)
		if v != 0 {
			clear(out)
			return nil
		}
		var r winRect
		v, _, _ = user.NewProc("GetWindowRect").Call(c.hwnd, uintptr(unsafe.Pointer(&r)))
		nw, nh := int(r.right-r.left), int(r.bottom-r.top)
		if v == 0 || nw < 1 || nh < 1 || nw > 8192 || nh > 8192 || int64(nw)*int64(nh) > 32_000_000 {
			return fmt.Errorf("Window unavailable or oversized")
		}
		if nw != sw || nh != sh || src == 0 {
			cleanupSrc()
			src, _, _ = gdi.NewProc("CreateCompatibleBitmap").Call(dc, uintptr(nw), uintptr(nh))
			if src == 0 {
				return fmt.Errorf("Window bitmap allocation failed")
			}
			srcOld, _, _ = gdi.NewProc("SelectObject").Call(mem, src)
			sw, sh = nw, nh
		}
		gdi.NewProc("PatBlt").Call(mem, 0, 0, uintptr(sw), uintptr(sh), 0x42)
		v, _, _ = user.NewProc("PrintWindow").Call(c.hwnd, mem, 2)
		if v == 0 {
			v, _, _ = user.NewProc("PrintWindow").Call(c.hwnd, mem, 0)
		}
		if v == 0 {
			return fmt.Errorf("Window does not support capture")
		}
		dw, dh := w, h
		if sw*h > sh*w {
			dh = max(1, sh*w/sw)
		} else {
			dw = max(1, sw*h/sh)
		}
		gdi.NewProc("PatBlt").Call(dst, 0, 0, uintptr(w), uintptr(h), 0x42)
		v, _, _ = gdi.NewProc("StretchBlt").Call(dst, uintptr((w-dw)/2), uintptr((h-dh)/2), uintptr(dw), uintptr(dh), mem, 0, 0, uintptr(sw), uintptr(sh), 0xcc0020)
		if v == 0 {
			return fmt.Errorf("Window scaling failed")
		}
		gdi.NewProc("GdiFlush").Call()
		p := unsafe.Slice((*byte)(unsafe.Pointer(bits)), w*h*4)
		for i, j := 0, 0; i < len(out); i, j = i+3, j+4 {
			copy(out[i:i+3], p[j:j+3])
		}
		if len(alpha) == w*h {
			for y := (h - dh) / 2; y < (h-dh)/2+dh; y++ {
				for x := (w - dw) / 2; x < (w-dw)/2+dw; x++ {
					alpha[y*w+x] = 255
				}
			}
		}
		return nil
	}, cleanup, nil
}
