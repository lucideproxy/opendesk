//go:build windows

package windows

import (
	"errors"
	"fmt"
	"unsafe"

	"github.com/lucideproxy/opendesk/host/internal/cursor/shapes"
)

var errUnreadable = errors.New("the system cursor image could not be read")

func standardArrow() (uintptr, error) {
	handle, _, err := loadCursor.Call(0, arrowCursor)
	if handle == 0 {
		return 0, fmt.Errorf("load the standard cursor: %w", err)
	}
	return handle, nil
}

func readImage(handle uintptr) (cursorImage, error) {
	duplicate, _, err := copyIcon.Call(handle)
	if duplicate == 0 {
		return cursorImage{}, fmt.Errorf("copy the cursor: %w", err)
	}
	defer func() { _, _, _ = destroyIcon.Call(duplicate) }()

	var info iconInfo
	if found, _, err := getIconInfo.Call(duplicate, uintptr(unsafe.Pointer(&info))); found == 0 {
		return cursorImage{}, fmt.Errorf("describe the cursor: %w", err)
	}
	defer func() {
		for _, bitmap := range []uintptr{info.mask, info.color} {
			if bitmap != 0 {
				_, _, _ = deleteObject.Call(bitmap)
			}
		}
	}()

	dc, _, err := createCompatibleDC.Call(0)
	if dc == 0 {
		return cursorImage{}, fmt.Errorf("prepare to read the cursor: %w", err)
	}
	defer func() { _, _, _ = deleteDC.Call(dc) }()

	image := cursorImage{hotspotX: int(info.hotspotX), hotspotY: int(info.hotspotY)}
	if image.mask, err = readBitmap(dc, info.mask); err != nil {
		return cursorImage{}, err
	}
	if info.color != 0 {
		if image.color, err = readBitmap(dc, info.color); err != nil {
			return cursorImage{}, err
		}
	}
	return image, nil
}

func readBitmap(dc, handle uintptr) (pixels, error) {
	var object bitmapObject
	if size, _, err := getObject.Call(handle, unsafe.Sizeof(object), uintptr(unsafe.Pointer(&object))); size == 0 {
		return pixels{}, fmt.Errorf("measure the cursor: %w", err)
	}
	width, height := int(object.width), int(object.height)
	if width < 1 || height < 1 || width > shapes.MaxPixelSide || height > 2*shapes.MaxPixelSide {
		return pixels{}, fmt.Errorf("%w: it is %d by %d pixels", errUnreadable, width, height)
	}
	info := bitmapInfo{header: bitmapInfoHeader{
		size: uint32(unsafe.Sizeof(bitmapInfoHeader{})), width: object.width, height: -object.height,
		planes: 1, bitCount: 8 * shapes.BytesPerPixel, compression: biRGB,
	}}
	read := pixels{bgra: make([]byte, width*height*shapes.BytesPerPixel), width: width, height: height}
	rows, _, err := getDIBits.Call(dc, handle, 0, uintptr(height),
		uintptr(unsafe.Pointer(unsafe.SliceData(read.bgra))), uintptr(unsafe.Pointer(&info)), dibRGBColors)
	if int(rows) != height {
		return pixels{}, fmt.Errorf("%w: %w", errUnreadable, err)
	}
	return read, nil
}
