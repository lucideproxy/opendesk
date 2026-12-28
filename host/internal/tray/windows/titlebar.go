//go:build windows

package windows

import (
	"unsafe"

	"github.com/lucideproxy/opendesk/host/internal/tray/windows/look"
	"github.com/lucideproxy/opendesk/host/internal/tray/windows/raster"
	"golang.org/x/sys/windows"
)

const (
	attributeDarkBefore20H1 = 19
	attributeDark           = 20
	attributeBorder         = 34
	attributeCaption        = 35
	attributeText           = 36
	systemDefault           = 0xffffffff
	firstColoredBuild       = 22000
)

func dressTitleBar(handle uintptr, shown theme, ground raster.Color, active bool) {
	dark := uint32(0)
	if shown.dark {
		dark = 1
	}
	if setAttribute(handle, attributeDark, dark) != nil {
		_ = setAttribute(handle, attributeDarkBefore20H1, dark)
	}
	if windowsBuild() < firstColoredBuild {
		return
	}
	border, caption, text := uint32(systemDefault), uint32(systemDefault), uint32(systemDefault)
	if !shown.plain {
		ink := look.InkMuted
		if active {
			ink = look.InkText
		}
		border, caption = uint32(systemColor(shown.palette.Border)), uint32(systemColor(ground))
		text = uint32(systemColor(shown.palette.Ink(ink)))
	}
	for attribute, color := range map[uint32]uint32{attributeBorder: border, attributeCaption: caption, attributeText: text} {
		_ = setAttribute(handle, attribute, color)
	}
}

func setAttribute(handle uintptr, attribute, value uint32) error {
	return windows.DwmSetWindowAttribute(windows.HWND(handle), attribute, unsafe.Pointer(&value), uint32(unsafe.Sizeof(value)))
}

func windowsBuild() uint32 {
	_, _, build := windows.RtlGetNtVersionNumbers()
	return build
}

func dressScrollBar(handle uintptr, shown theme) {
	name := "Explorer"
	if shown.dark {
		name = "DarkMode_Explorer"
	}
	call(setWindowTheme, handle, uintptr(unsafe.Pointer(wide(name))), 0)
}

func repaintTitleBar(handle uintptr, active bool) {
	if windowsBuild() < firstColoredBuild {
		call(sendMessage, handle, wmFrameActivate, flag(!active), 0)
		call(sendMessage, handle, wmFrameActivate, flag(active), 0)
	}
}
