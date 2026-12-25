//go:build windows

package singleinstance

import (
	"syscall"
	"unsafe"
)

var (
	kernel32         = syscall.NewLazyDLL("kernel32.dll")
	procCreateMutexW = kernel32.NewProc("CreateMutexW")
	procCloseHandle  = kernel32.NewProc("CloseHandle")
)

const errorAlreadyExists = 183

// Lock holds a Windows named mutex to prevent multiple simultaneous CtrlQR instances.
type Lock struct {
	handle uintptr
}

// Acquire tries to acquire a per-user named mutex. Returns (lock, true) if this is
// the sole instance, or (nil, false) if another instance is already running.
func Acquire(name string) (*Lock, bool) {
	p, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return nil, true
	}
	h, _, lastErr := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(p)))
	if h == 0 {
		return nil, true
	}
	if errno, ok := lastErr.(syscall.Errno); ok && errno == errorAlreadyExists {
		procCloseHandle.Call(h)
		return nil, false
	}
	return &Lock{handle: h}, true
}

// Release frees the OS mutex handle on clean exit.
func (l *Lock) Release() {
	if l != nil && l.handle != 0 {
		procCloseHandle.Call(l.handle)
		l.handle = 0
	}
}
