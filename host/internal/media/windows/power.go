//go:build windows

package windows

import (
	"log/slog"

	"golang.org/x/sys/windows"
)

const (
	staysUntilReleased = 0x80000000
	keepsComputerOn    = 0x00000001
	keepsDisplayOn     = 0x00000002
	pointerMoves       = 0x0001
)

var (
	user                    = windows.NewLazySystemDLL("user32.dll")
	setThreadExecutionState = kernel.NewProc("SetThreadExecutionState")
	mouseEvent              = user.NewProc("mouse_event")
)

func keepDisplayOn() (release func()) {
	previous, _, err := setThreadExecutionState.Call(staysUntilReleased | keepsComputerOn | keepsDisplayOn)
	if previous == 0 {
		slog.Warn("the display may fall asleep while it is shared", "error", err)
	}
	_, _, _ = mouseEvent.Call(pointerMoves, 0, 0, 0, 0)
	return func() { _, _, _ = setThreadExecutionState.Call(staysUntilReleased) }
}
