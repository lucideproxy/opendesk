//go:build windows

package windows

import (
	"image"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	hidden              = 0
	shownInactive       = 4
	shownRestored       = 9
	keepSize            = 0x0001
	keepOrder           = 0x0004
	keepPicture         = 0x0008
	keepInactive        = 0x0010
	dropPicture         = 0x0100
	redrawAll           = 0x0001 | 0x0004 | 0x0080
	redrawNow           = 0x0100
	nearestMonitor      = 2
	windowProcedureSlot = ^uintptr(3)
)

func setText(window uintptr, text string) {
	call(setWindowText, window, uintptr(unsafe.Pointer(wide(text))))
}

func textOf(window uintptr) string {
	text := make([]uint16, call(getWindowTextLength, window)+1)
	call(getWindowText, window, uintptr(unsafe.Pointer(unsafe.SliceData(text))), uintptr(len(text)))
	return windows.UTF16ToString(text)
}

func clientSize(window uintptr) image.Point {
	var area windows.Rect
	call(getClientRect, window, uintptr(unsafe.Pointer(&area)))
	return fromRect(area).Size()
}

func frameOf(window uintptr) image.Rectangle {
	var area windows.Rect
	call(getWindowRect, window, uintptr(unsafe.Pointer(&area)))
	return fromRect(area)
}

func isVisible(window uintptr) bool { return windows.IsWindowVisible(windows.HWND(window)) }

func redraw(window uintptr, when uintptr) { call(redrawWindow, window, 0, 0, redrawAll|when) }

func moveTo(window, above uintptr, area image.Rectangle, flags uintptr) {
	call(setWindowPos, window, above,
		uintptr(area.Min.X), uintptr(area.Min.Y), uintptr(area.Dx()), uintptr(area.Dy()), flags|keepInactive)
}

func workAreaAround(window uintptr) image.Rectangle {
	return workAreaOf(call(monitorFromWindow, window, nearestMonitor))
}

func workAreaAtCursor() image.Rectangle {
	var at point
	call(getCursorPos, uintptr(unsafe.Pointer(&at)))
	return workAreaOf(call(monitorFromPoint, uintptr(uint32(at.x))|uintptr(uint32(at.y))<<32, nearestMonitor))
}

func workAreaOf(monitor uintptr) image.Rectangle {
	info := monitorInfo{size: uint32(unsafe.Sizeof(monitorInfo{}))}
	call(getMonitorInfo, monitor, uintptr(unsafe.Pointer(&info)))
	return fromRect(info.work)
}

func flag(set bool) uintptr {
	if set {
		return 1
	}
	return 0
}
