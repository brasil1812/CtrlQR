//go:build windows

package tray

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

var (
	kernel32               = syscall.NewLazyDLL("kernel32.dll")
	user32                 = syscall.NewLazyDLL("user32.dll")
	shell32                = syscall.NewLazyDLL("shell32.dll")
	procGetModuleHandleW   = kernel32.NewProc("GetModuleHandleW")
	procRegisterClassExW   = user32.NewProc("RegisterClassExW")
	procCreateWindowExW    = user32.NewProc("CreateWindowExW")
	procDefWindowProcW     = user32.NewProc("DefWindowProcW")
	procDestroyWindow      = user32.NewProc("DestroyWindow")
	procPostQuitMessage    = user32.NewProc("PostQuitMessage")
	procPostMessageW       = user32.NewProc("PostMessageW")
	procGetMessageW        = user32.NewProc("GetMessageW")
	procTranslateMessage   = user32.NewProc("TranslateMessage")
	procDispatchMessageW   = user32.NewProc("DispatchMessageW")
	procCreatePopupMenu    = user32.NewProc("CreatePopupMenu")
	procAppendMenuW        = user32.NewProc("AppendMenuW")
	procTrackPopupMenu     = user32.NewProc("TrackPopupMenu")
	procDestroyMenu        = user32.NewProc("DestroyMenu")
	procGetCursorPos       = user32.NewProc("GetCursorPos")
	procSetForegroundWin   = user32.NewProc("SetForegroundWindow")
	procLoadIconW          = user32.NewProc("LoadIconW")
	procLoadImageW         = user32.NewProc("LoadImageW")
	procDestroyIcon        = user32.NewProc("DestroyIcon")
	procShellNotifyIconW   = shell32.NewProc("Shell_NotifyIconW")
)

const (
	wmClose         = 0x0010
	wmDestroy       = 0x0002
	wmCommand       = 0x0111
	wmApp           = 0x8000
	wmTrayCallback  = wmApp + 1
	wmLButtonDblClk = 0x0203
	wmLButtonUp     = 0x0202
	wmRButtonUp     = 0x0205

	nimAdd    = 0x00000000
	nimDelete = 0x00000002

	nifMessage = 0x00000001
	nifIcon    = 0x00000002
	nifTip     = 0x00000004

	mfString    = 0x00000000
	mfSeparator = 0x00000800

	tpmRightButton = 0x0002
	tpmBottomAlign = 0x0020

	idiApplication = 32512
	imageIcon      = 1
	lrLoadFromFile = 0x0010
	lrDefaultSize  = 0x0040

	menuOpenQR = 1001
	menuReset  = 1002
	menuQuit   = 1003
)

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type point struct {
	x, y int32
}

type msg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
}

type notifyIconDataW struct {
	cbSize           uint32
	hWnd             uintptr
	uID              uint32
	uFlags           uint32
	uCallbackMessage uint32
	hIcon            uintptr
	szTip            [128]uint16
	dwState          uint32
	dwStateMask      uint32
	szInfo           [256]uint16
	uVersion         uint32
	szInfoTitle      [64]uint16
	dwInfoFlags      uint32
	guidItem         [16]byte
	hBalloonIcon     uintptr
}

type Callbacks struct {
	OnOpen  func()
	OnReset func()
	OnQuit  func()
}

type Tray struct {
	mu   sync.Mutex
	hwnd uintptr
	nid  notifyIconDataW
	cb   Callbacks
	done chan struct{}
}

var (
	activeMu   sync.Mutex
	activeTray *Tray
)

// Start launches the Windows System Tray icon on a dedicated OS thread.
func Start(tooltip string, iconICO []byte, cb Callbacks) *Tray {
	t := &Tray{
		cb:   cb,
		done: make(chan struct{}),
	}

	activeMu.Lock()
	activeTray = t
	activeMu.Unlock()

	go t.run(tooltip, iconICO)
	return t
}

// Quit removes the tray icon and terminates the tray message loop.
func (t *Tray) Quit() {
	if t == nil {
		return
	}
	t.mu.Lock()
	hwnd := t.hwnd
	t.mu.Unlock()
	if hwnd != 0 {
		procPostMessageW.Call(hwnd, wmClose, 0, 0)
	}
	<-t.done
}

func (t *Tray) run(tooltip string, iconICO []byte) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(t.done)

	hInst, _, _ := procGetModuleHandleW.Call(0)
	className, _ := syscall.UTF16PtrFromString("CtrlQRTrayWindowClass")
	winName, _ := syscall.UTF16PtrFromString("CtrlQR")

	wc := wndClassExW{
		cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(wndProc),
		hInstance:     hInst,
		lpszClassName: className,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	hwnd, _, _ := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(winName)),
		0,
		0, 0, 0, 0,
		0, 0, hInst, 0,
	)
	if hwnd == 0 {
		return
	}

	t.mu.Lock()
	t.hwnd = hwnd
	t.mu.Unlock()

	hIcon, customIcon, iconPath := loadTrayIcon(iconICO)
	if iconPath != "" {
		defer os.Remove(iconPath)
	}
	if customIcon && hIcon != 0 {
		defer procDestroyIcon.Call(hIcon)
	}

	t.nid = notifyIconDataW{
		cbSize:           uint32(unsafe.Sizeof(notifyIconDataW{})),
		hWnd:             hwnd,
		uID:              1,
		uFlags:           nifMessage | nifIcon | nifTip,
		uCallbackMessage: wmTrayCallback,
		hIcon:            hIcon,
	}
	tipUTF16, _ := syscall.UTF16FromString(tooltip)
	copy(t.nid.szTip[:], tipUTF16)

	procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&t.nid)))
	defer procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&t.nid)))

	var m msg
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func (t *Tray) showContextMenu(hwnd uintptr) {
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer procDestroyMenu.Call(menu)

	appendMenuItem(menu, mfString, menuOpenQR, "Abrir Painel / QR Code")
	appendMenuItem(menu, mfString, menuReset, "Desconectar / Novo QR")
	procAppendMenuW.Call(menu, mfSeparator, 0, 0)
	appendMenuItem(menu, mfString, menuQuit, "Encerrar CtrlQR")

	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	procSetForegroundWin.Call(hwnd)
	procTrackPopupMenu.Call(menu, tpmRightButton|tpmBottomAlign, uintptr(pt.x), uintptr(pt.y), 0, hwnd, 0)
}

func appendMenuItem(menu uintptr, flags, id uintptr, label string) {
	p, _ := syscall.UTF16PtrFromString(label)
	procAppendMenuW.Call(menu, flags, id, uintptr(unsafe.Pointer(p)))
}

func wndProc(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	activeMu.Lock()
	t := activeTray
	activeMu.Unlock()

	switch message {
	case wmTrayCallback:
		if t != nil {
			switch uint32(lParam) {
			case wmLButtonDblClk, wmLButtonUp:
				if t.cb.OnOpen != nil {
					go t.cb.OnOpen()
				}
			case wmRButtonUp:
				t.showContextMenu(hwnd)
			}
		}
		return 0

	case wmCommand:
		if t != nil {
			switch uint32(wParam & 0xFFFF) {
			case menuOpenQR:
				if t.cb.OnOpen != nil {
					go t.cb.OnOpen()
				}
			case menuReset:
				if t.cb.OnReset != nil {
					go t.cb.OnReset()
				}
			case menuQuit:
				if t.cb.OnQuit != nil {
					go t.cb.OnQuit()
				}
			}
		}
		return 0

	case wmClose:
		procDestroyWindow.Call(hwnd)
		return 0

	case wmDestroy:
		procPostQuitMessage.Call(0)
		return 0
	}

	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)
	return r
}

func loadTrayIcon(iconICO []byte) (uintptr, bool, string) {
	if len(iconICO) > 0 {
		tmpPath := filepath.Join(os.TempDir(), fmt.Sprintf("ctrlqr-tray-%d.ico", os.Getpid()))
		if err := os.WriteFile(tmpPath, iconICO, 0o600); err == nil {
			p, _ := syscall.UTF16PtrFromString(tmpPath)
			h, _, _ := procLoadImageW.Call(0, uintptr(unsafe.Pointer(p)), imageIcon, 0, 0, lrLoadFromFile|lrDefaultSize)
			if h != 0 {
				return h, true, tmpPath
			}
			_ = os.Remove(tmpPath)
		}
	}
	h, _, _ := procLoadIconW.Call(0, idiApplication)
	return h, false, ""
}
