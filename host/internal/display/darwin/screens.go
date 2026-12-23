//go:build darwin

package darwin

/*
#include <CoreGraphics/CoreGraphics.h>
*/
import "C"

import "github.com/lucideproxy/opendesk/host/internal/display"

const retina = 2

type area struct{ x, y, width, height float64 }

type mode struct{ points, pixels, hertz int }

type screens struct {
	main   func() uint32
	bounds func(id uint32) area
	mode   func(id uint32) mode
}

func macScreens() screens {
	return screens{main: func() uint32 { return uint32(C.CGMainDisplayID()) }, bounds: boundsOf, mode: modeOf}
}

func boundsOf(id uint32) area {
	bounds := C.CGDisplayBounds(C.CGDirectDisplayID(id))
	return area{
		x: float64(bounds.origin.x), y: float64(bounds.origin.y),
		width: float64(bounds.size.width), height: float64(bounds.size.height),
	}
}

func modeOf(id uint32) mode {
	current := C.CGDisplayCopyDisplayMode(C.CGDirectDisplayID(id))
	if current == 0 {
		return mode{}
	}
	defer C.CGDisplayModeRelease(current)
	return mode{
		points: int(C.CGDisplayModeGetWidth(current)),
		pixels: int(C.CGDisplayModeGetPixelWidth(current)),
		hertz:  int(C.CGDisplayModeGetRefreshRate(current)),
	}
}

func (a area) isEmpty() bool { return a.width <= 0 || a.height <= 0 }

func (a area) isSized(size display.Size) bool {
	return a.width == float64(size.Width) && a.height == float64(size.Height)
}

func (a area) display(id uint32, scale float64, isVirtual bool, revision int) Display {
	return Display{
		ID: id, X: a.x, Y: a.y, Width: a.width, Height: a.height, Scale: scale, IsVirtual: isVirtual, Revision: revision,
	}
}

func (m mode) scale() float64 {
	if m.points <= 0 || m.pixels <= 0 {
		return 1
	}
	return float64(m.pixels) / float64(m.points)
}

func (m mode) virtualScale(shown area, size display.Size) float64 {
	if m.pixels > 0 && float64(m.points) == shown.width {
		return m.scale()
	}
	return retina * float64(size.Width) / shown.width
}
