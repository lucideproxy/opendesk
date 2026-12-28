//go:build windows

package windows

import (
	"image"
	"testing"
	"unsafe"

	"github.com/lucideproxy/opendesk/host/internal/tray/windows/raster"
)

var (
	setViewportOrigin = gdi32.NewProc("SetViewportOrgEx")
	saveDrawing       = gdi32.NewProc("SaveDC")
	restoreDrawing    = gdi32.NewProc("RestoreDC")
	flushDrawing      = gdi32.NewProc("GdiFlush")
	clientToScreen    = user32.NewProc("ClientToScreen")
)

func pictureOf(t *testing.T, shown *window) raster.Canvas {
	t.Helper()
	drawing, err := newSheet(shown.plan.Size)
	if err != nil {
		t.Fatal(err)
	}
	defer drawing.release()
	shown.draw(drawing)
	origin := clientOrigin(shown.handle)
	for _, child := range shown.controls {
		at, saved := frameOf(child.handle).Min.Sub(origin), call(saveDrawing, drawing.dc)
		call(setViewportOrigin, drawing.dc, uintptr(at.X), uintptr(at.Y), 0)
		call(sendMessage, child.handle, wmPrintClient, drawing.dc, 0)
		call(restoreDrawing, drawing.dc, saved)
	}
	call(flushDrawing)
	copied := raster.New(drawing.Size)
	copy(copied.Pixels, drawing.Pixels)
	return copied
}

func clientOrigin(window uintptr) image.Point {
	var at point
	call(clientToScreen, window, uintptr(unsafe.Pointer(&at)))
	return image.Pt(int(at.x), int(at.y))
}
