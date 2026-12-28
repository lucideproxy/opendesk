//go:build windows

package windows

import (
	"image"
	"strings"
	"unsafe"

	"github.com/lucideproxy/opendesk/host/internal/tray/windows/layout"
	"golang.org/x/sys/windows"
)

const (
	regular        = 400
	semibold       = 600
	anyCharset     = 1
	faceNameLength = 32
	wholeText      = ^uintptr(0)
)

type face struct {
	size, weight float64
	names        []string
}

var faces = [layout.FontCount]face{
	layout.FontStrong:    {14, semibold, []string{"Segoe UI Variable Text Semibold", "Segoe UI Semibold", "Segoe UI"}},
	layout.FontBody:      {14, regular, []string{"Segoe UI Variable Text", "Segoe UI"}},
	layout.FontDetail:    {12, regular, []string{"Segoe UI Variable Small", "Segoe UI"}},
	layout.FontCode:      {18, semibold, []string{"Cascadia Mono", "Consolas"}},
	layout.FontSmallCode: {14, semibold, []string{"Cascadia Mono", "Consolas"}},
}

type fontSet struct {
	handles [layout.FontCount]uintptr
	dc      uintptr
}

func newFontSet(dc uintptr, scale layout.Scale) *fontSet {
	made := &fontSet{dc: dc}
	for font, wanted := range faces {
		made.handles[font] = made.create(wanted, scale)
	}
	return made
}

func (f *fontSet) create(wanted face, scale layout.Scale) (font uintptr) {
	for _, name := range wanted.names {
		if font != 0 {
			call(deleteObject, font)
		}
		font = call(createFont, uintptr(-scale.Pixels(wanted.size)), 0, 0, 0, uintptr(wanted.weight), 0, 0, 0,
			anyCharset, 0, 0, 0, 0, uintptr(unsafe.Pointer(wide(name))))
		if strings.EqualFold(f.nameOf(font), name) {
			break
		}
	}
	return font
}

func (f *fontSet) nameOf(font uintptr) string {
	previous, name := call(selectObject, f.dc, font), make([]uint16, faceNameLength)
	call(getTextFace, f.dc, uintptr(len(name)), uintptr(unsafe.Pointer(unsafe.SliceData(name))))
	call(selectObject, f.dc, previous)
	return windows.UTF16ToString(name)
}

func (f *fontSet) measure(font layout.Font, text string, width int) image.Point {
	previous, bounds := call(selectObject, f.dc, f.handles[font]), windows.Rect{Right: int32(width)}
	call(drawText, f.dc, uintptr(unsafe.Pointer(wide(text))), wholeText, uintptr(unsafe.Pointer(&bounds)), paragraph|drawMeasured)
	call(selectObject, f.dc, previous)
	return fromRect(bounds).Size()
}

func (f *fontSet) release() {
	for _, font := range f.handles {
		call(deleteObject, font)
	}
}
