//go:build windows

package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

const cameraClass64 = "{5C2CD55C-92AD-4999-8666-912BD3E70010}"
const cameraClass32 = "{5C2CD55C-92AD-4999-8666-912BD3E70020}"

func knownCameraDir() (string, error) {
	// FOLDERID_ProgramFiles, resolved by Windows rather than a user-supplied path.
	id := guid{0x905e63b6, 0xc1bf, 0x494e, [8]byte{0xb2, 0x9c, 0x65, 0xb7, 0x32, 0xd3, 0xd2, 0x1a}}
	var p *uint16
	r, _, _ := syscall.NewLazyDLL("shell32.dll").NewProc("SHGetKnownFolderPath").Call(uintptr(unsafe.Pointer(&id)), 0, 0, uintptr(unsafe.Pointer(&p)))
	if int32(r) < 0 || p == nil {
		return "", fmt.Errorf("Cannot locate Program Files (0x%08x)", uint32(r))
	}
	defer syscall.NewLazyDLL("ole32.dll").NewProc("CoTaskMemFree").Call(uintptr(unsafe.Pointer(p)))
	var buf []uint16
	for i := 0; i < 32768; i++ {
		v := *(*uint16)(unsafe.Add(unsafe.Pointer(p), 2*i))
		if v == 0 {
			break
		}
		buf = append(buf, v)
	}
	return filepath.Join(syscall.UTF16ToString(buf), "VirtualBlend", "Camera"), nil
}
func windowsDirectory() (string, error) {
	var b [32768]uint16
	n, _, e := kernel.NewProc("GetSystemWindowsDirectoryW").Call(uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	if n == 0 || n >= uintptr(len(b)) {
		return "", fmt.Errorf("Cannot locate Windows directory: %v", e)
	}
	return syscall.UTF16ToString(b[:n]), nil
}
func cameraDLLPath(dir string, bits int) string {
	return filepath.Join(dir, fmt.Sprintf("VirtualBlendCamera%d.dll", bits))
}

// Read the actual server path from the matching registry view. Missing keys are normal.
func cameraRegistryPath(key string, bits int) (string, error) {
	view := uint32(0x0100)
	if bits == 32 {
		view = 0x0200
	}
	path := `SOFTWARE\Classes\CLSID\` + key + `\InprocServer32`
	var k syscall.Handle
	err := syscall.RegOpenKeyEx(syscall.HKEY_LOCAL_MACHINE, utf(path), 0, 0x20019|view, &k)
	if err == syscall.ERROR_FILE_NOT_FOUND || err == syscall.Errno(3) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer syscall.RegCloseKey(k)
	var n uint32
	if err = syscall.RegQueryValueEx(k, nil, nil, nil, nil, &n); err != nil {
		return "", err
	}
	if n < 2 || n > 65536 {
		return "", fmt.Errorf("Invalid camera registry path")
	}
	b := make([]uint16, (n+1)/2)
	if err = syscall.RegQueryValueEx(k, nil, nil, nil, (*byte)(unsafe.Pointer(&b[0])), &n); err != nil {
		return "", err
	}
	return syscall.UTF16ToString(b), nil
}
func cameraRegistered(bits int) bool {
	key := cameraClass64
	if bits == 32 {
		key = cameraClass32
	}
	p, e := cameraRegistryPath(key, bits)
	if e != nil {
		return false
	}
	dir, e := knownCameraDir()
	if e != nil || !equalWindowsPath(p, cameraDLLPath(dir, bits)) {
		return false
	}
	expected, e := cameraBinary(bits)
	if e != nil {
		return false
	}
	installed, e := os.ReadFile(cameraDLLPath(dir, bits))
	return e == nil && bytes.Equal(installed, expected)
}

// The unmodified filters share upstream COM identifiers. Do not overwrite or
// unregister a separate Unity Capture installation, including multi-device setups.
func checkCameraConflicts(dir string) error {
	for _, bits := range []int{32, 64} {
		base := 0x10
		if bits == 32 {
			base = 0x20
		}
		for i := 0; i <= 74; i++ {
			key := fmt.Sprintf("{5C2CD55C-92AD-4999-8666-912BD3E700%02X}", base+i)
			p, err := cameraRegistryPath(key, bits)
			if err != nil {
				return fmt.Errorf("Cannot check existing camera registration: %w", err)
			}
			if p != "" && !equalWindowsPath(p, cameraDLLPath(dir, bits)) {
				return fmt.Errorf("A separate UnityCapture installation is registered. Remove it with its own uninstaller before installing VirtualBlend Camera. No registration was changed")
			}
		}
	}
	return nil
}
func equalWindowsPath(a, b string) bool {
	return filepath.Clean(a) != "." && strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}
func cameraInstalled() bool { return cameraRegistered(64) && cameraRegistered(32) }
func registerCameraFile(win, path string, bits int, remove bool) error {
	system := "System32"
	if bits == 32 {
		system = "SysWOW64"
	}
	args := []string{"/s"}
	if remove {
		args = append(args, "/u")
	} else {
		args = append(args, "/i:UnityCaptureName=VirtualBlend Camera")
	}
	args = append(args, path)
	c := exec.Command(filepath.Join(win, system, "regsvr32.exe"), args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if err := c.Run(); err != nil {
		return fmt.Errorf("%d-bit camera registration failed: %w. Close apps using the camera and retry", bits, err)
	}
	return nil
}
func cameraInstallAction(remove bool) error {
	dir, e := knownCameraDir()
	if e != nil {
		return e
	}
	win, e := windowsDirectory()
	if e != nil {
		return e
	}
	if err := checkCameraConflicts(dir); err != nil {
		return err
	}
	if remove {
		var first error
		for _, bits := range []int{32, 64} {
			p := cameraDLLPath(dir, bits)
			if _, err := os.Stat(p); os.IsNotExist(err) {
				continue
			} else if err != nil {
				if first == nil {
					first = err
				}
				continue
			}
			expected, payloadErr := cameraBinary(bits)
			actual, readErr := os.ReadFile(p)
			if payloadErr != nil || readErr != nil || !bytes.Equal(expected, actual) {
				return fmt.Errorf("Installed camera file does not match the embedded filter. Repair it before removing")
			}
			if err := registerCameraFile(win, p, bits, true); err != nil {
				if first == nil {
					first = err
				}
				continue
			}
			if err := os.Remove(p); err != nil && !os.IsNotExist(err) && first == nil {
				first = err
			}
		}
		if first != nil {
			return first
		}
		if cameraRegistered(32) || cameraRegistered(64) {
			return fmt.Errorf("Camera registration remains; repair the installation before removing it")
		}
		_ = os.Remove(filepath.Join(dir, "UPSTREAM-NOTICES.txt"))
		_ = os.Remove(dir)
		return nil
	}
	if !cameraPayloadReady() {
		return fmt.Errorf("This build has no embedded camera filters. Download the complete release")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	// Never load DLLs from the download directory or from a temporary/user-writable directory.
	for _, bits := range []int{32, 64} {
		data, err := cameraBinary(bits)
		if err != nil {
			return err
		}
		p := cameraDLLPath(dir, bits)
		if old, err := os.ReadFile(p); err == nil {
			if bytes.Equal(old, data) {
				continue
			}
			return fmt.Errorf("An unexpected camera DLL already exists. Remove the old version before installing this release")
		} else if !os.IsNotExist(err) {
			return err
		}
		f, err := os.CreateTemp(dir, "camera-*.tmp")
		if err != nil {
			return err
		}
		tmp := f.Name()
		_, we := f.Write(data)
		ce := f.Close()
		if we != nil || ce != nil {
			_ = os.Remove(tmp)
			return fmt.Errorf("Could not write camera component")
		}
		if err = os.Rename(tmp, p); err != nil {
			_ = os.Remove(tmp)
			return fmt.Errorf("Cannot replace camera filter: %w. Close receiving applications first", err)
		}
	}
	notice, _ := cameraPayload.ReadFile("camera_payload/UPSTREAM-NOTICES.txt")
	if err := os.WriteFile(filepath.Join(dir, "UPSTREAM-NOTICES.txt"), notice, 0644); err != nil {
		return err
	}
	for _, bits := range []int{32, 64} {
		if err := registerCameraFile(win, cameraDLLPath(dir, bits), bits, false); err != nil {
			return err
		}
	}
	if !cameraInstalled() {
		return fmt.Errorf("Both filters did not register successfully")
	}
	return nil
}

// Launch only this executable with a fixed, explicit elevated registration command.
type cameraShellExecuteInfo struct {
	Size, Mask                        uint32
	HWND                              uintptr
	Verb, File, Parameters, Directory *uint16
	Show                              int32
	Instance, IDList, Class, ClassKey uintptr
	HotKey                            uint32
	Icon, Process                     uintptr
}

func cameraElevated(remove bool) error {
	path, e := os.Executable()
	if e != nil {
		return e
	}
	arg := "--install-camera"
	if remove {
		arg = "--uninstall-camera"
	}
	info := cameraShellExecuteInfo{Mask: 0x40, Verb: utf("runas"), File: utf(path), Parameters: utf(arg), Show: 1}
	info.Size = uint32(unsafe.Sizeof(info))
	r, _, e := syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteExW").Call(uintptr(unsafe.Pointer(&info)))
	runtime.KeepAlive(&info)
	if r == 0 || info.Process == 0 {
		return fmt.Errorf("Camera setup was cancelled or could not start: %v", e)
	}
	defer unityCloseHandle(info.Process)
	if !unityWait(info.Process, 0xffffffff) {
		return fmt.Errorf("Camera setup could not be completed")
	}
	var code uint32
	r, _, e = kernel.NewProc("GetExitCodeProcess").Call(info.Process, uintptr(unsafe.Pointer(&code)))
	if r == 0 || code != 0 {
		return fmt.Errorf("Camera setup did not complete successfully. Check the setup message and close camera apps before retrying")
	}
	return nil
}
