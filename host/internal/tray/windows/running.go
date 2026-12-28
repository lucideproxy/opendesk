//go:build windows

package windows

import (
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	findPatience = 3 * time.Second
	findInterval = 50 * time.Millisecond

	errorBox   = 0x00000010
	boxInFront = 0x00010000
)

func ShowRunning() bool {
	for deadline := time.Now().Add(findPatience); ; time.Sleep(findInterval) {
		window := call(findWindow, uintptr(unsafe.Pointer(wide(WindowClass))), 0)
		if window != 0 {
			return askToShow(window)
		}
		if time.Now().After(deadline) {
			return false
		}
	}
}

func askToShow(window uintptr) bool {
	var process uint32
	if _, err := windows.GetWindowThreadProcessId(windows.HWND(window), &process); err != nil {
		return false
	}
	call(allowForeground, uintptr(process))
	return call(postMessage, window, uintptr(showMessage()), 0, 0) != 0
}

func ShowFailure(message string) {
	call(messageBox, 0, uintptr(unsafe.Pointer(wide(message))), uintptr(unsafe.Pointer(wide(appName))), errorBox|boxInFront)
}
