//go:build windows

package windows

import (
	"image"
	"unsafe"

	"github.com/lucideproxy/opendesk/host/internal/tray/windows/raster"
)

const (
	bitsPerPixel  = 32
	copyPixels    = 0x00cc0020
	noBackground  = 1
	drawCenter    = 0x0001
	drawMiddle    = 0x0004
	drawWrapped   = 0x0010
	drawOneLine   = 0x0020
	drawMeasured  = 0x0400
	drawNoPrefix  = 0x0800
	drawLikeField = 0x2000

	paragraph = drawWrapped | drawNoPrefix | drawLikeField
	caption   = drawCenter | drawMiddle | drawOneLine | drawNoPrefix
	oneLine   = drawMiddle | drawOneLine | drawNoPrefix
)

type sheet struct {
	raster.Canvas
	dc, bitmap, previous uintptr
}

func newSheet(size image.Point) (*sheet, error) {
	dc, err := attempt("prepare a drawing", createCompatibleDC, 0)
	if err != nil {
		return nil, err
	}
	header := bitmapHeader{
		size: uint32(unsafe.Sizeof(bitmapHeader{})), width: int32(size.X), height: -int32(size.Y), planes: 1, bitsPerPixel: bitsPerPixel,
	}
	var pixels *uint32
	bitmap, err := attempt("make room for a drawing", createDIBSection,
		dc, uintptr(unsafe.Pointer(&header)), 0, uintptr(unsafe.Pointer(&pixels)), 0, 0)
	if err != nil {
		call(deleteDC, dc)
		return nil, err
	}
	return &sheet{
		Canvas: raster.Canvas{Pixels: unsafe.Slice(pixels, size.X*size.Y), Size: size},
		dc:     dc, bitmap: bitmap, previous: call(selectObject, dc, bitmap),
	}, nil
}

func (s *sheet) write(text string, area image.Rectangle, font uintptr, color raster.Color, format uintptr) {
	writeText(s.dc, text, area, font, color, format)
}

func (s *sheet) copyTo(target uintptr) {
	call(bitBlt, target, 0, 0, uintptr(s.Size.X), uintptr(s.Size.Y), s.dc, 0, 0, copyPixels)
}

func (s *sheet) release() {
	call(selectObject, s.dc, s.previous)
	call(deleteObject, s.bitmap)
	call(deleteDC, s.dc)
}

func writeText(dc uintptr, text string, area image.Rectangle, font uintptr, color raster.Color, format uintptr) {
	previous, bounds := call(selectObject, dc, font), toRect(area)
	call(setTextColor, dc, systemColor(color))
	call(setBackgroundMode, dc, noBackground)
	call(drawText, dc, uintptr(unsafe.Pointer(wide(text))), wholeText, uintptr(unsafe.Pointer(&bounds)), format)
	call(selectObject, dc, previous)
}

func systemColor(color raster.Color) uintptr {
	return uintptr(color&0xff<<16 | color&0xff00 | color>>16&0xff)
}

func fromSystemColor(value uintptr) raster.Color {
	return raster.Color(value&0xff<<16 | value&0xff00 | value>>16&0xff)
}
