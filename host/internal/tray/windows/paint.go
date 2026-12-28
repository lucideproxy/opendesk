//go:build windows

package windows

import (
	"image"
	"unsafe"
)

func answerPaint(window uintptr, id uint32, wParam uintptr, paint func(*sheet)) {
	size := clientSize(window)
	if id == wmPrintClient {
		paintOn(wParam, size, paint)
		return
	}
	var painting paintStruct
	dc := call(beginPaint, window, uintptr(unsafe.Pointer(&painting)))
	paintOn(dc, size, paint)
	call(endPaint, window, uintptr(unsafe.Pointer(&painting)))
}

func paintOn(dc uintptr, size image.Point, paint func(*sheet)) {
	if dc == 0 || size.X <= 0 || size.Y <= 0 {
		return
	}
	drawing, err := newSheet(size)
	if err != nil {
		return
	}
	defer drawing.release()
	paint(drawing)
	drawing.copyTo(dc)
}
