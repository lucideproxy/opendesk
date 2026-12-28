//go:build windows

package windows

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/lucideproxy/opendesk/host/internal/media/performance"
)

const (
	powerThrottling       = 4
	throttlingVersion     = 1
	limitsSpeed           = 0x1
	ignoresTimerPrecision = 0x4
	finestTimer           = 1
)

type throttlingState struct{ version, controlled, limited uint32 }

var setProcessInformation = windows.NewLazySystemDLL("kernel32.dll").NewProc("SetProcessInformation")

var (
	fullSpeed      = performance.Step{Name: "full processor speed", Begin: refuseThrottling}
	higherPriority = performance.Step{Name: "higher priority", Begin: raisePriority}
	preciseClock   = performance.Step{Name: "precise clock", Begin: refineClock}
)

func refuseThrottling() (func() error, error) {
	err := controlThrottling(limitsSpeed | ignoresTimerPrecision)
	if err != nil {
		err = controlThrottling(limitsSpeed)
	}
	if err != nil {
		return nil, err
	}
	return func() error { return controlThrottling(0) }, nil
}

func controlThrottling(controlled uint32) error {
	if err := setProcessInformation.Find(); err != nil {
		return err
	}
	state := throttlingState{version: throttlingVersion, controlled: controlled}
	done, _, err := setProcessInformation.Call(uintptr(windows.CurrentProcess()), powerThrottling,
		uintptr(unsafe.Pointer(&state)), unsafe.Sizeof(state))
	if done == 0 {
		return fmt.Errorf("change how Windows saves power: %w", err)
	}
	return nil
}

func raisePriority() (func() error, error) {
	usual, err := windows.GetPriorityClass(windows.CurrentProcess())
	if err != nil {
		return nil, fmt.Errorf("read the priority: %w", err)
	}
	if usual == windows.HIGH_PRIORITY_CLASS || usual == windows.REALTIME_PRIORITY_CLASS {
		return func() error { return nil }, nil
	}
	if err := setPriority(windows.ABOVE_NORMAL_PRIORITY_CLASS); err != nil {
		return nil, err
	}
	return func() error { return setPriority(usual) }, nil
}

func setPriority(class uint32) error {
	if err := windows.SetPriorityClass(windows.CurrentProcess(), class); err != nil {
		return fmt.Errorf("change the priority: %w", err)
	}
	return nil
}

func refineClock() (func() error, error) {
	if err := windows.TimeBeginPeriod(finestTimer); err != nil {
		return nil, fmt.Errorf("make the clock more precise: %w", err)
	}
	return func() error { return windows.TimeEndPeriod(finestTimer) }, nil
}
