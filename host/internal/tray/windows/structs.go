//go:build windows

package windows

import (
	"image"

	"golang.org/x/sys/windows"
)

type point struct{ x, y int32 }

type message struct {
	window  uintptr
	id      uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	at      point
	private uint32
}

type windowClass struct {
	size                               uint32
	style                              uint32
	procedure                          uintptr
	classExtra, windowExtra            int32
	instance, icon, cursor, background uintptr
	menuName, className                *uint16
	smallIcon                          uintptr
}

type paintStruct struct {
	dc       uintptr
	erase    int32
	area     windows.Rect
	restore  int32
	update   int32
	reserved [32]byte
}

type bitmapHeader struct {
	size                 uint32
	width, height        int32
	planes, bitsPerPixel uint16
	compression          uint32
	imageSize            uint32
	xPerMeter, yPerMeter int32
	used, important      uint32
}

type monitorInfo struct {
	size    uint32
	monitor windows.Rect
	work    windows.Rect
	flags   uint32
}

type scrollInfo struct {
	size, mask         uint32
	least, most        int32
	page               uint32
	position, tracking int32
}

type mouseTracking struct {
	size, flags uint32
	window      uintptr
	hoverTime   uint32
}

type highContrast struct {
	size, flags uint32
	scheme      *uint16
}

type notifyIcon struct {
	size         uint32
	window       uintptr
	id           uint32
	flags        uint32
	callback     uint32
	icon         uintptr
	tip          [128]uint16
	state        uint32
	stateMask    uint32
	info         [256]uint16
	version      uint32
	infoTitle    [64]uint16
	infoFlags    uint32
	identifier   windows.GUID
	balloonImage uintptr
}

func fromRect(area windows.Rect) image.Rectangle {
	return image.Rect(int(area.Left), int(area.Top), int(area.Right), int(area.Bottom))
}

func toRect(area image.Rectangle) windows.Rect {
	return windows.Rect{
		Left: int32(area.Min.X), Top: int32(area.Min.Y), Right: int32(area.Max.X), Bottom: int32(area.Max.Y),
	}
}
