//go:build windows

package windows

import (
	"errors"
	"fmt"

	"golang.org/x/sys/windows"
)

const perMonitorAwareV2 = ^uintptr(3)

var setProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")

func UsePhysicalPixels() error {
	done, _, err := setProcessDpiAwarenessContext.Call(perMonitorAwareV2)
	if done == 0 && !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		return fmt.Errorf("measure the screen in physical pixels: %w", err)
	}
	return nil
}
