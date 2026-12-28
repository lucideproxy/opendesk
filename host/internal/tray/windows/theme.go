//go:build windows

package windows

import (
	"unsafe"

	"github.com/lucideproxy/opendesk/host/internal/tray/windows/draw"
	"github.com/lucideproxy/opendesk/host/internal/tray/windows/look"
	"github.com/lucideproxy/opendesk/host/internal/tray/windows/raster"
	"golang.org/x/sys/windows/registry"
)

const (
	personalizationKey = `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`
	readHighContrast   = 0x0042
	highContrastOn     = 0x1

	colorWindow        = 5
	colorWindowText    = 8
	colorHighlight     = 13
	colorHighlightText = 14
	colorButton        = 15
	colorGrayText      = 17
	colorButtonText    = 18
)

type theme struct {
	palette *look.Palette
	status  draw.StatusColors
	dark    bool
	plain   bool
}

func readTheme() theme {
	if contrastIsHigh() {
		return contrastTheme(systemColors())
	}
	return themeFor(prefersLight("AppsUseLightTheme"), prefersLight("SystemUsesLightTheme"))
}

func themeFor(lightApps, lightTaskbar bool) theme {
	shown := theme{palette: look.Dark, status: draw.StatusColors{Mark: 0xffffff, Good: 0x63dfa0, Warn: 0xf3bd55}, dark: true}
	if lightApps {
		shown.palette, shown.dark = look.Light, false
	}
	if lightTaskbar {
		shown.status = draw.StatusColors{Mark: 0x000000, Good: 0x1f9d5f, Warn: 0xb7791f}
	}
	return shown
}

func contrastTheme(system look.SystemColors) theme {
	text := system.WindowText
	return theme{palette: look.Contrast(system), status: draw.StatusColors{Mark: text, Good: text, Warn: text}, plain: true}
}

func prefersLight(setting string) bool {
	key, err := registry.OpenKey(registry.CURRENT_USER, personalizationKey, registry.QUERY_VALUE)
	if err != nil {
		return true
	}
	value, _, err := key.GetIntegerValue(setting)
	return key.Close() != nil || err != nil || value != 0
}

func contrastIsHigh() bool {
	setting := highContrast{size: uint32(unsafe.Sizeof(highContrast{}))}
	read := call(systemParametersInfo, readHighContrast, uintptr(setting.size), uintptr(unsafe.Pointer(&setting)), 0)
	return read != 0 && setting.flags&highContrastOn != 0
}

func systemColors() look.SystemColors {
	read := func(index uintptr) raster.Color { return fromSystemColor(call(getSysColor, index)) }
	return look.SystemColors{
		Window: read(colorWindow), WindowText: read(colorWindowText),
		Button: read(colorButton), ButtonText: read(colorButtonText),
		Highlight: read(colorHighlight), HighlightText: read(colorHighlightText),
		GrayText: read(colorGrayText),
	}
}
