//go:build windows

package gdi

import (
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/bgra"
)

const (
	bitsPerPixel = 32
	uncompressed = 0
	directColors = 0
	copyPixels   = 0x00cc0020
)

var (
	errNoMemory = errors.New("Windows has no room for a copy of the screen")
	errRefused  = errors.New("Windows refused without a reason")
)

type bitmapInfo struct {
	size              uint32
	width, height     int32
	planes, bits      uint16
	compression       uint32
	imageSize         uint32
	densityX          int32
	densityY          int32
	usedColors        uint32
	importantColors   uint32
	unusedColorsTable uint32
}

const headerSize = unsafe.Offsetof(bitmapInfo{}.unusedColorsTable)

type Canvas struct {
	content  bgra.Bitmap
	context  uintptr
	section  uintptr
	original uintptr
}

func NewCanvas(size media.Size) (*Canvas, error) {
	context, _, _ := createContext.Call(wholeScreen)
	if context == 0 {
		return nil, errNoMemory
	}
	described := bitmapInfo{
		size: uint32(headerSize), width: int32(size.Width), height: -int32(size.Height),
		planes: 1, bits: bitsPerPixel, compression: uncompressed,
	}
	var pixels *byte
	section, _, _ := createSection.Call(context, uintptr(unsafe.Pointer(&described)), directColors,
		uintptr(unsafe.Pointer(&pixels)), 0, 0)
	if section == 0 || pixels == nil {
		_, _, _ = deleteContext.Call(context)
		return nil, errNoMemory
	}
	original, _, _ := selectObject.Call(context, section)
	stride := size.Width * bgra.PixelBytes
	return &Canvas{
		content: bgra.Bitmap{Size: size, Stride: stride, Pixels: unsafe.Slice(pixels, stride*size.Height)},
		context: context, section: section, original: original,
	}, nil
}

func (c *Canvas) Content() bgra.Bitmap { return c.content }

func (c *Canvas) CopyScreen(left, top int) error {
	screen, _, err := openScreen.Call(wholeScreen)
	if screen == 0 {
		return fmt.Errorf("open the screen: %w", reason(err))
	}
	defer func() { _, _, _ = closeScreen.Call(wholeScreen, screen) }()
	return c.copyFrom(screen, left, top)
}

func (c *Canvas) copyFrom(source uintptr, left, top int) error {
	copied, _, err := copyBits.Call(c.context, 0, 0, uintptr(c.content.Size.Width), uintptr(c.content.Size.Height),
		source, uintptr(left), uintptr(top), copyPixels)
	if copied == 0 {
		return fmt.Errorf("copy the screen: %w", reason(err))
	}
	_, _, _ = finishDrawing.Call()
	return nil
}

func reason(err error) error {
	if errors.Is(err, windows.ERROR_SUCCESS) {
		return errRefused
	}
	return err
}

func (c *Canvas) Close() {
	_, _, _ = selectObject.Call(c.context, c.original)
	_, _, _ = deleteObject.Call(c.section)
	_, _, _ = deleteContext.Call(c.context)
	c.content.Pixels = nil
}
