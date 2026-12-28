//go:build windows

package windows

import "unsafe"

const (
	inputMouse    = 0
	inputKeyboard = 1
)

const (
	mouseMove        = 0x0001
	mouseLeftDown    = 0x0002
	mouseLeftUp      = 0x0004
	mouseRightDown   = 0x0008
	mouseRightUp     = 0x0010
	mouseMiddleDown  = 0x0020
	mouseMiddleUp    = 0x0040
	mouseXDown       = 0x0080
	mouseXUp         = 0x0100
	mouseWheel       = 0x0800
	mouseHWheel      = 0x1000
	mouseVirtualDesk = 0x4000
	mouseAbsolute    = 0x8000

	xButtonBack    = 0x0001
	xButtonForward = 0x0002
)

const (
	keyExtended = 0x0001
	keyRelease  = 0x0002
	keyUnicode  = 0x0004
	keyScanCode = 0x0008
)

type mouseInput struct {
	dx, dy int32
	data   uint32
	flags  uint32
	time   uint32
	extra  uintptr
}

type keyboardInput struct {
	virtualKey uint16
	scanCode   uint16
	flags      uint32
	time       uint32
	extra      uintptr
}

type rawInput struct {
	kind  uint32
	mouse mouseInput
}

type rawKeyboardInput struct {
	kind     uint32
	keyboard keyboardInput
	_        [unsafe.Sizeof(mouseInput{}) - unsafe.Sizeof(keyboardInput{})]byte
}

func mouseEvent(event mouseInput) rawInput { return rawInput{kind: inputMouse, mouse: event} }

func keyboardEvent(event keyboardInput) rawInput {
	raw := rawKeyboardInput{kind: inputKeyboard, keyboard: event}
	return *(*rawInput)(unsafe.Pointer(&raw))
}
