//go:build windows

package windows

import (
	"testing"
	"unsafe"

	"github.com/lucideproxy/opendesk/host/internal/cursor/shapes"
)

var (
	createIconIndirect = user32.NewProc("CreateIconIndirect")
	createBitmap       = gdi32.NewProc("CreateBitmap")
	createDIBSection   = gdi32.NewProc("CreateDIBSection")
)

func TestStructuresMatchTheWindowsLayout(t *testing.T) {
	var cursor cursorInfo
	var icon iconInfo
	var bitmap bitmapObject
	for name, check := range map[string]struct{ got, want uintptr }{
		"CURSORINFO":           {unsafe.Sizeof(cursor), 24},
		"CURSORINFO.hCursor":   {unsafe.Offsetof(cursor.cursor), 8},
		"CURSORINFO.ptScreen":  {unsafe.Offsetof(cursor.screenX), 16},
		"ICONINFO":             {unsafe.Sizeof(icon), 32},
		"ICONINFO.hbmMask":     {unsafe.Offsetof(icon.mask), 16},
		"BITMAP":               {unsafe.Sizeof(bitmap), 32},
		"BITMAP.bmBits":        {unsafe.Offsetof(bitmap.bits), 24},
		"BITMAPINFOHEADER":     {unsafe.Sizeof(bitmapInfoHeader{}), 40},
		"BITMAPINFO.bmiColors": {unsafe.Offsetof(bitmapInfo{}.colors), 40},
	} {
		if check.got != check.want {
			t.Errorf("%s is %d, want %d", name, check.got, check.want)
		}
	}
}

func monochromeBitmap(t *testing.T, width, height int, rows []byte) uintptr {
	t.Helper()
	bitmap, _, err := createBitmap.Call(uintptr(width), uintptr(height), 1, 1, uintptr(unsafe.Pointer(&rows[0])))
	if bitmap == 0 {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _, _ = deleteObject.Call(bitmap) })
	return bitmap
}

func makeCursor(t *testing.T, mask, color uintptr) uintptr {
	t.Helper()
	info := iconInfo{hotspotX: 3, hotspotY: 4, mask: mask, color: color}
	cursor, _, err := createIconIndirect.Call(uintptr(unsafe.Pointer(&info)))
	if cursor == 0 {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _, _ = destroyIcon.Call(cursor) })
	return cursor
}

func TestARealMonochromeCursorIsReadBack(t *testing.T) {
	rows := make([]byte, 32*4*2)
	for y := range 32 {
		copy(rows[y*4:], []byte{0b00110000, 0, 0, 0})
		copy(rows[(32+y)*4:], []byte{0b01010000, 0, 0, 0})
	}
	read, err := readImage(makeCursor(t, monochromeBitmap(t, 32, 64, rows), 0))
	if err != nil {
		t.Fatal(err)
	}
	if read.color.bgra != nil || read.mask.width != 32 || read.mask.height != 64 || read.hotspotX != 3 || read.hotspotY != 4 {
		t.Fatalf("read %dx%d hotspot %d,%d", read.mask.width, read.mask.height, read.hotspotX, read.hotspotY)
	}
	painting, err := read.paint()
	if err != nil {
		t.Fatal(err)
	}
	want := []painted{inkPixel, inkPixel, clearPixel, invertingPixel, inkPixel}
	for x, kind := range want {
		if painting.kinds[x] != kind {
			t.Errorf("pixel %d is %d, want %d", x, painting.kinds[x], kind)
		}
	}
	if painting.colors[0] != black || painting.colors[1] != white {
		t.Errorf("colors %v %v", painting.colors[0], painting.colors[1])
	}
}

func TestARealAlphaCursorIsReadBackUpright(t *testing.T) {
	info := bitmapInfo{header: bitmapInfoHeader{
		size: 40, width: 32, height: -32, planes: 1, bitCount: 32,
	}}
	var bits unsafe.Pointer
	color, _, err := createDIBSection.Call(0, uintptr(unsafe.Pointer(&info)), dibRGBColors,
		uintptr(unsafe.Pointer(&bits)), 0, 0)
	if color == 0 {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _, _ = deleteObject.Call(color) })
	copy(unsafe.Slice((*byte)(bits), 4), []byte{0, 0, 255, 128})

	read, err := readImage(makeCursor(t, monochromeBitmap(t, 32, 32, make([]byte, 32*4)), color))
	if err != nil {
		t.Fatal(err)
	}
	look := shapes.NewLook()
	if err := read.look(1, look); err != nil {
		t.Fatal(err)
	}
	if got := at(look, 0, 0); got != (rgba{128, 0, 0, 128}) {
		t.Errorf("top left %v", got)
	}
	if got := at(look, 0, 31); got != (rgba{}) {
		t.Errorf("bottom left %v", got)
	}
}

func TestTheStandardCursorsAreReadable(t *testing.T) {
	for name, identifier := range map[string]uintptr{"arrow": arrowCursor, "beam": 32513, "wait": 32514, "hand": 32649} {
		handle, _, err := loadCursor.Call(0, identifier)
		if handle == 0 {
			t.Fatalf("%s: %v", name, err)
		}
		read, err := readImage(handle)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		look := shapes.NewLook()
		if err := read.look(1, look); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		shape, err := shapes.Encode(look, shapes.Shrink)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		t.Logf("%s: color=%t %vx%v hotspot %v,%v", name, read.color.bgra != nil,
			shape.Width, shape.Height, shape.HotspotX, shape.HotspotY)
	}
}

func TestTheStandardArrowStandsInForAnUnreadableCursor(t *testing.T) {
	r := &reading{system: windowsSystem(), info: cursorInfo{flags: cursorShowing, cursor: 1}, scale: 1}
	look := shapes.NewLook()
	for range failuresUntilArrow - 1 {
		if err := r.look(look); err == nil {
			t.Fatal("a cursor that isn't there was read")
		}
	}
	if err := r.look(look); err != nil || look.Width == 0 {
		t.Errorf("%vx%v %v", look.Width, look.Height, err)
	}
}

func TestOnlySharedCursorsAreStandard(t *testing.T) {
	arrow, err := standardArrow()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("the arrow keeps its default look: %t", isStandard(arrow))
	own := makeCursor(t, monochromeBitmap(t, 32, 64, make([]byte, 32*4*2)), 0)
	if isStandard(own) {
		t.Error("an app's own cursor counts as standard")
	}
}

func TestTheRealCursorStateCanBeAsked(t *testing.T) {
	info, err := readCursorInfo()
	t.Logf("%+v %v", info, err)
}
