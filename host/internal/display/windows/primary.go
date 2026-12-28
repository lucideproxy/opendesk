//go:build windows

package windows

import (
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	standardDPI      = 96
	effectiveDPI     = 0
	defaultToPrimary = 1
	deviceNameLength = 32
)

var (
	user32           = windows.NewLazySystemDLL("user32.dll")
	monitorFromPoint = user32.NewProc("MonitorFromPoint")
	getMonitorInfo   = user32.NewProc("GetMonitorInfoW")
	getDpiForMonitor = windows.NewLazySystemDLL("shcore.dll").NewProc("GetDpiForMonitor")
)

var ErrNoDisplay = errors.New("there is no display to share")

type Display struct {
	Device        string
	X, Y          int
	Width, Height int
	Scale         float64
}

type monitorInfo struct {
	size    uint32
	monitor windows.Rect
	work    windows.Rect
	flags   uint32
	device  [deviceNameLength]uint16
}

func Primary() (Display, error) {
	monitor, _, _ := monitorFromPoint.Call(0, defaultToPrimary)
	if monitor == 0 {
		return Display{}, ErrNoDisplay
	}
	info := monitorInfo{size: uint32(unsafe.Sizeof(monitorInfo{}))}
	if found, _, err := getMonitorInfo.Call(monitor, uintptr(unsafe.Pointer(&info))); found == 0 {
		return Display{}, fmt.Errorf("read the main display: %w", err)
	}
	area := info.monitor
	if area.Right <= area.Left || area.Bottom <= area.Top {
		return Display{}, ErrNoDisplay
	}
	return Display{
		Device: windows.UTF16ToString(info.device[:]),
		X:      int(area.Left),
		Y:      int(area.Top),
		Width:  int(area.Right - area.Left),
		Height: int(area.Bottom - area.Top),
		Scale:  scaleOf(monitor),
	}, nil
}

func scaleOf(monitor uintptr) float64 {
	var horizontal, vertical uint32
	failure, _, _ := getDpiForMonitor.Call(monitor, effectiveDPI,
		uintptr(unsafe.Pointer(&horizontal)), uintptr(unsafe.Pointer(&vertical)))
	if failure != 0 || horizontal == 0 {
		return 1
	}
	return float64(horizontal) / standardDPI
}
