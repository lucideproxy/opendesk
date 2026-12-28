//go:build windows

package windows

import "golang.org/x/sys/windows"

var (
	user32 = windows.NewLazySystemDLL("user32.dll")
	gdi32  = windows.NewLazySystemDLL("gdi32.dll")

	getCursorInfo = user32.NewProc("GetCursorInfo")
	loadCursor    = user32.NewProc("LoadCursorW")
	copyIcon      = user32.NewProc("CopyIcon")
	destroyIcon   = user32.NewProc("DestroyIcon")
	getIconInfo   = user32.NewProc("GetIconInfo")

	createCompatibleDC = gdi32.NewProc("CreateCompatibleDC")
	deleteDC           = gdi32.NewProc("DeleteDC")
	deleteObject       = gdi32.NewProc("DeleteObject")
	getObject          = gdi32.NewProc("GetObjectW")
	getDIBits          = gdi32.NewProc("GetDIBits")
)

const (
	arrowCursor   = 32512
	cursorShowing = 0x1
	biRGB         = 0
	dibRGBColors  = 0
)

type cursorInfo struct {
	size    uint32
	flags   uint32
	cursor  uintptr
	screenX int32
	screenY int32
}

type iconInfo struct {
	isIcon   int32
	hotspotX uint32
	hotspotY uint32
	mask     uintptr
	color    uintptr
}

type bitmapObject struct {
	kind       int32
	width      int32
	height     int32
	widthBytes int32
	planes     uint16
	bitsPixel  uint16
	bits       uintptr
}

type bitmapInfoHeader struct {
	size          uint32
	width         int32
	height        int32
	planes        uint16
	bitCount      uint16
	compression   uint32
	sizeImage     uint32
	xPelsPerMeter int32
	yPelsPerMeter int32
	clrUsed       uint32
	clrImportant  uint32
}

type bitmapInfo struct {
	header bitmapInfoHeader
	colors [3]uint32
}
