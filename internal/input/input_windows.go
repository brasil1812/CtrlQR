//go:build windows && amd64

package input

import (
	"sync"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var (
	user32              = syscall.NewLazyDLL("user32.dll")
	procSendInput       = user32.NewProc("SendInput")
	procLockWorkStation = user32.NewProc("LockWorkStation")

	heldMu      sync.Mutex
	heldButtons = map[string]bool{}
)

const (
	inputMouse    = 0
	inputKeyboard = 1

	mouseEventfMove       = 0x0001
	mouseEventfLeftDown   = 0x0002
	mouseEventfLeftUp     = 0x0004
	mouseEventfRightDown  = 0x0008
	mouseEventfRightUp    = 0x0010
	mouseEventfMiddleDown = 0x0020
	mouseEventfMiddleUp   = 0x0040
	mouseEventfWheel      = 0x0800

	keyEventfKeyUp   = 0x0002
	keyEventfUnicode = 0x0004
)

// Common Windows Virtual-Key codes.
const (
	VKBack           uint16 = 0x08
	VKTab            uint16 = 0x09
	VKReturn         uint16 = 0x0D
	VKShift          uint16 = 0x10
	VKControl        uint16 = 0x11
	VKMenu           uint16 = 0x12 // Alt
	VKEscape         uint16 = 0x1B
	VKSpace          uint16 = 0x20
	VKPrior          uint16 = 0x21 // Page Up
	VKNext           uint16 = 0x22 // Page Down
	VKLeft           uint16 = 0x25
	VKUp             uint16 = 0x26
	VKRight          uint16 = 0x27
	VKDown           uint16 = 0x28
	VKB              uint16 = 0x42
	VKD              uint16 = 0x44
	VKF              uint16 = 0x46
	VKL              uint16 = 0x4C
	VKP              uint16 = 0x50
	VKW              uint16 = 0x57
	VKLWin           uint16 = 0x5B
	VKF5             uint16 = 0x74
	VKVolumeMute     uint16 = 0xAD
	VKVolumeDown     uint16 = 0xAE
	VKVolumeUp       uint16 = 0xAF
	VKMediaNextTrack uint16 = 0xB0
	VKMediaPrevTrack uint16 = 0xB1
	VKMediaPlayPause uint16 = 0xB3
)

type mouseInput struct {
	dx          int32
	dy          int32
	mouseData   uint32
	dwFlags     uint32
	time        uint32
	dwExtraInfo uintptr
}

type keybdInput struct {
	wVk         uint16
	wScan       uint16
	dwFlags     uint32
	time        uint32
	dwExtraInfo uintptr
}

// On 64-bit Windows, INPUT is 40 bytes: 4-byte type + 4-byte padding + 32-byte union.
type inputUnion struct {
	itype uint32
	_     uint32
	mi    mouseInput
}

type keyInputUnion struct {
	itype uint32
	_     uint32
	ki    keybdInput
	_     [8]byte // pad to 40 bytes to match sizeof(INPUT) on amd64
}

// Compile-time assertions guaranteeing exact 40-byte Win32 INPUT struct size on amd64.
var (
	_ [40 - unsafe.Sizeof(inputUnion{})]byte
	_ [unsafe.Sizeof(inputUnion{}) - 40]byte
	_ [40 - unsafe.Sizeof(keyInputUnion{})]byte
	_ [unsafe.Sizeof(keyInputUnion{}) - 40]byte
)

func sendMouse(mi mouseInput) {
	in := inputUnion{
		itype: inputMouse,
		mi:    mi,
	}
	procSendInput.Call(
		1,
		uintptr(unsafe.Pointer(&in)),
		unsafe.Sizeof(in),
	)
}

func sendKeys(inputs []keyInputUnion) {
	if len(inputs) == 0 {
		return
	}
	procSendInput.Call(
		uintptr(len(inputs)),
		uintptr(unsafe.Pointer(&inputs[0])),
		unsafe.Sizeof(inputs[0]),
	)
}

// MoveMouse moves the cursor relative to its current position.
func MoveMouse(dx, dy int32) {
	if dx == 0 && dy == 0 {
		return
	}
	sendMouse(mouseInput{
		dx:      dx,
		dy:      dy,
		dwFlags: mouseEventfMove,
	})
}

// MouseDown presses and holds a mouse button ("left", "right", "middle").
func MouseDown(button string) {
	var flag uint32
	switch button {
	case "left":
		flag = mouseEventfLeftDown
	case "right":
		flag = mouseEventfRightDown
	case "middle":
		flag = mouseEventfMiddleDown
	default:
		return
	}
	heldMu.Lock()
	heldButtons[button] = true
	heldMu.Unlock()
	sendMouse(mouseInput{dwFlags: flag})
}

// MouseUp releases a held mouse button ("left", "right", "middle").
func MouseUp(button string) {
	var flag uint32
	switch button {
	case "left":
		flag = mouseEventfLeftUp
	case "right":
		flag = mouseEventfRightUp
	case "middle":
		flag = mouseEventfMiddleUp
	default:
		return
	}
	heldMu.Lock()
	delete(heldButtons, button)
	heldMu.Unlock()
	sendMouse(mouseInput{dwFlags: flag})
}

// ReleaseAll safely releases any currently held mouse buttons (prevents stuck drag on disconnect).
func ReleaseAll() {
	heldMu.Lock()
	if len(heldButtons) == 0 {
		heldMu.Unlock()
		return
	}
	toRelease := make([]string, 0, len(heldButtons))
	for b := range heldButtons {
		toRelease = append(toRelease, b)
		delete(heldButtons, b)
	}
	heldMu.Unlock()

	for _, b := range toRelease {
		switch b {
		case "left":
			sendMouse(mouseInput{dwFlags: mouseEventfLeftUp})
		case "right":
			sendMouse(mouseInput{dwFlags: mouseEventfRightUp})
		case "middle":
			sendMouse(mouseInput{dwFlags: mouseEventfMiddleUp})
		}
	}
}

// HeldButtonCount returns how many mouse buttons are currently tracked as held down.
func HeldButtonCount() int {
	heldMu.Lock()
	defer heldMu.Unlock()
	return len(heldButtons)
}

// ClickMouse performs a mouse click ("left", "right", "middle", "double").
func ClickMouse(button string) {
	switch button {
	case "left":
		sendMouse(mouseInput{dwFlags: mouseEventfLeftDown})
		sendMouse(mouseInput{dwFlags: mouseEventfLeftUp})
	case "right":
		sendMouse(mouseInput{dwFlags: mouseEventfRightDown})
		sendMouse(mouseInput{dwFlags: mouseEventfRightUp})
	case "middle":
		sendMouse(mouseInput{dwFlags: mouseEventfMiddleDown})
		sendMouse(mouseInput{dwFlags: mouseEventfMiddleUp})
	case "double":
		sendMouse(mouseInput{dwFlags: mouseEventfLeftDown})
		sendMouse(mouseInput{dwFlags: mouseEventfLeftUp})
		sendMouse(mouseInput{dwFlags: mouseEventfLeftDown})
		sendMouse(mouseInput{dwFlags: mouseEventfLeftUp})
	}
}

// ScrollMouse scrolls vertically (positive = up, negative = down).
func ScrollMouse(delta int32) {
	if delta == 0 {
		return
	}
	sendMouse(mouseInput{
		mouseData: uint32(delta),
		dwFlags:   mouseEventfWheel,
	})
}

// KeyTap presses and releases a single virtual key.
func KeyTap(vk uint16) {
	sendKeys([]keyInputUnion{
		{itype: inputKeyboard, ki: keybdInput{wVk: vk}},
		{itype: inputKeyboard, ki: keybdInput{wVk: vk, dwFlags: keyEventfKeyUp}},
	})
}

// KeyCombo presses all keys in order and releases them in reverse order.
func KeyCombo(vks ...uint16) {
	if len(vks) == 0 {
		return
	}
	inputs := make([]keyInputUnion, 0, len(vks)*2)
	for _, vk := range vks {
		inputs = append(inputs, keyInputUnion{
			itype: inputKeyboard,
			ki:    keybdInput{wVk: vk},
		})
	}
	for i := len(vks) - 1; i >= 0; i-- {
		inputs = append(inputs, keyInputUnion{
			itype: inputKeyboard,
			ki:    keybdInput{wVk: vks[i], dwFlags: keyEventfKeyUp},
		})
	}
	sendKeys(inputs)
}

// LockWorkStation locks the Windows desktop natively.
func LockWorkStation() {
	procLockWorkStation.Call()
}

// TypeText sends a UTF-8 string as Unicode keyboard events (layout-independent, including surrogate pairs).
func TypeText(text string) {
	if text == "" {
		return
	}
	units := utf16.Encode([]rune(text))
	inputs := make([]keyInputUnion, 0, len(units)*2)
	for _, u := range units {
		if u == '\r' {
			continue
		}
		if u == '\n' {
			inputs = append(inputs,
				keyInputUnion{itype: inputKeyboard, ki: keybdInput{wVk: VKReturn}},
				keyInputUnion{itype: inputKeyboard, ki: keybdInput{wVk: VKReturn, dwFlags: keyEventfKeyUp}},
			)
			continue
		}
		if u == '\t' {
			inputs = append(inputs,
				keyInputUnion{itype: inputKeyboard, ki: keybdInput{wVk: VKTab}},
				keyInputUnion{itype: inputKeyboard, ki: keybdInput{wVk: VKTab, dwFlags: keyEventfKeyUp}},
			)
			continue
		}
		if u < 0x20 {
			continue
		}
		inputs = append(inputs,
			keyInputUnion{itype: inputKeyboard, ki: keybdInput{wScan: u, dwFlags: keyEventfUnicode}},
			keyInputUnion{itype: inputKeyboard, ki: keybdInput{wScan: u, dwFlags: keyEventfUnicode | keyEventfKeyUp}},
		)
	}
	sendKeys(inputs)
}
