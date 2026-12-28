//go:build windows

package windows

import (
	"fmt"
	"time"
	"unsafe"

	displaywindows "github.com/lucideproxy/opendesk/host/internal/display/windows"
	"golang.org/x/sys/windows"
)

const (
	metricSwapButtons   = 23
	metricDesktopX      = 76
	metricDesktopY      = 77
	metricDesktopWidth  = 78
	metricDesktopHeight = 79
)

var (
	user32           = windows.NewLazySystemDLL("user32.dll")
	sendInput        = user32.NewProc("SendInput")
	getCursorPos     = user32.NewProc("GetCursorPos")
	setCursorPos     = user32.NewProc("SetCursorPos")
	getSystemMetrics = user32.NewProc("GetSystemMetrics")
)

type point struct{ x, y int32 }

type area struct{ x, y, width, height int }

type system struct {
	display   func() (area, error)
	desktop   func() area
	cursor    func() (point, error)
	setCursor func(point) error
	swapped   func() bool
	send      func([]rawInput) (int, error)
	now       func() time.Time

	mousePresent func() bool
	mouseKeys    func() (mouseKeys, error)
	setMouseKeys func(mouseKeys) error
	pointer      *pointerKeeper
}

func windowsSystem() system {
	return system{
		display:   sharedDisplay,
		desktop:   virtualDesktop,
		cursor:    cursorPosition,
		setCursor: placeCursor,
		swapped:   func() bool { return metric(metricSwapButtons) != 0 },
		send:      injectInput,
		now:       time.Now,

		mousePresent: func() bool { return metric(metricMousePresent) != 0 },
		mouseKeys:    readMouseKeys,
		setMouseKeys: writeMouseKeys,
		pointer:      &sharedPointer,
	}
}

func sharedDisplay() (area, error) {
	shown, err := displaywindows.Primary()
	return area{x: shown.X, y: shown.Y, width: shown.Width, height: shown.Height}, err
}

func metric(index uintptr) int {
	value, _, _ := getSystemMetrics.Call(index)
	return int(int32(value))
}

func virtualDesktop() area {
	return area{
		x: metric(metricDesktopX), y: metric(metricDesktopY),
		width: metric(metricDesktopWidth), height: metric(metricDesktopHeight),
	}
}

func cursorPosition() (point, error) {
	var at point
	if found, _, err := getCursorPos.Call(uintptr(unsafe.Pointer(&at))); found == 0 {
		return point{}, fmt.Errorf("read the cursor position: %w", err)
	}
	return at, nil
}

func placeCursor(to point) error {
	if moved, _, err := setCursorPos.Call(uintptr(to.x), uintptr(to.y)); moved == 0 {
		return fmt.Errorf("place the cursor: %w", err)
	}
	return nil
}

func injectInput(events []rawInput) (int, error) {
	sent, _, err := sendInput.Call(uintptr(len(events)),
		uintptr(unsafe.Pointer(unsafe.SliceData(events))), unsafe.Sizeof(rawInput{}))
	return int(uint32(sent)), err
}
