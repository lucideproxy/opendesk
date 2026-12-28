//go:build darwin

package darwin

/*
#cgo CFLAGS: -mmacosx-version-min=13.0 -fobjc-arc -Wall
#cgo LDFLAGS: -framework AppKit -framework CoreGraphics -framework CoreFoundation
#include "native.h"
*/
import "C"

import (
	"errors"
	"unsafe"

	"github.com/lucideproxy/opendesk/host/internal/cursor/shapes"
	displaydarwin "github.com/lucideproxy/opendesk/host/internal/display/darwin"
)

func macSource(shared *displaydarwin.Shared) shapes.Source {
	return shapes.Source{
		Display:  func() (shapes.Area, error) { return areaOf(shared) },
		Location: cursorLocation,
		Visible:  func() bool { return bool(C.od_cursor_visible()) },
		Look:     readLook,
		Scale:    scalePixels,
	}
}

func areaOf(shared *displaydarwin.Shared) (shapes.Area, error) {
	shown, err := shared.Current()
	return shapes.Area{
		X: shown.X, Y: shown.Y, Width: shown.Width, Height: shown.Height, PointWidth: shown.Width,
	}, err
}

func cursorLocation() (shapes.Point, error) {
	var location C.CGPoint
	if !C.od_cursor_location(&location) {
		return shapes.Point{}, errors.New("CoreGraphics could not read the cursor position")
	}
	return shapes.Point{X: float64(location.x), Y: float64(location.y)}, nil
}

func readLook(into *shapes.Look) error {
	var image C.CursorImage
	buffer := into.Buffer()
	switch C.od_cursor_read(&image, (*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(buffer))), shapes.MaxPixelSide) {
	case C.CursorRead:
	case C.CursorMissing:
		return errors.New("macOS reported no system cursor")
	default:
		return errors.New("the system cursor image could not be drawn")
	}
	into.Width, into.Height = float64(image.width), float64(image.height)
	into.Hotspot = shapes.Point{X: float64(image.hotspotX), Y: float64(image.hotspotY)}
	into.Pixels.Resize(int(image.pixelWidth), int(image.pixelHeight))
	return nil
}

func scalePixels(source shapes.Bitmap, width, height int) (shapes.Bitmap, error) {
	target := shapes.NewBitmap(width, height)
	if !C.od_cursor_scale(
		(*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(source.Data))), C.int(source.Width), C.int(source.Height),
		(*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(target.Data))), C.int(width), C.int(height),
	) {
		return shapes.Bitmap{}, errors.New("CoreGraphics could not scale the cursor")
	}
	return target, nil
}
