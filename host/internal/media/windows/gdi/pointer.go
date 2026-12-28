//go:build windows

package gdi

import (
	"fmt"
	"unsafe"
)

const (
	pointerShown = 1
	drawNormally = 3
)

type pointerInfo struct {
	size  uint32
	flags uint32
	shape uintptr
	x, y  int32
}

type shapeInfo struct {
	isIcon     int32
	hotX, hotY uint32
	mask       uintptr
	color      uintptr
}

func (c *Canvas) DrawPointer(left, top int) error {
	pointer := pointerInfo{size: uint32(unsafe.Sizeof(pointerInfo{}))}
	if found, _, err := findPointer.Call(uintptr(unsafe.Pointer(&pointer))); found == 0 {
		return fmt.Errorf("find the pointer: %w", reason(err))
	}
	if pointer.flags != pointerShown || pointer.shape == 0 {
		return nil
	}
	return c.drawPointerShape(pointer.shape, int(pointer.x)-left, int(pointer.y)-top)
}

func (c *Canvas) drawPointerShape(shape uintptr, x, y int) error {
	const originalSize, firstFrame, noBrush = 0, 0, 0
	hotX, hotY, err := hotSpot(shape)
	if err != nil {
		return err
	}
	drawn, _, err := drawShape.Call(c.context, uintptr(x-hotX), uintptr(y-hotY), shape,
		originalSize, originalSize, firstFrame, noBrush, drawNormally)
	if drawn == 0 {
		return fmt.Errorf("draw the pointer: %w", reason(err))
	}
	_, _, _ = finishDrawing.Call()
	return nil
}

func hotSpot(shape uintptr) (x, y int, err error) {
	var info shapeInfo
	if found, _, err := describeShape.Call(shape, uintptr(unsafe.Pointer(&info))); found == 0 {
		return 0, 0, fmt.Errorf("read the shape of the pointer: %w", reason(err))
	}
	for _, bitmap := range []uintptr{info.mask, info.color} {
		if bitmap != 0 {
			_, _, _ = deleteObject.Call(bitmap)
		}
	}
	return int(info.hotX), int(info.hotY), nil
}
