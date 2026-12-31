//go:build windows

package windows

import (
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/tray/windows/look"
	"github.com/lucideproxy/opendesk/host/internal/tray/windows/raster"
)

func (a *app) changeTheme(lightApps, lightTaskbar bool) {
	a.visit(func() {
		a.tray.views.appearance.load = func() theme { return themeFor(lightApps, lightTaskbar) }
	})
	call(sendMessage, a.host, wmSettingChange, 0, 0)
}

func (a *app) background() (shown raster.Color) {
	a.visit(func() {
		home := a.tray.views.home
		drawn := pictureOf(a.t, home.window)
		shown = drawn.At(1, drawn.Size.Y-1)
	})
	return shown
}

func TestTheWindowsFollowTheSystemTheme(t *testing.T) {
	a := open(t, false, readyState)
	a.changeTheme(true, true)
	if got := a.background(); got != look.Light.Background {
		t.Errorf("the light background is %06x", got)
	}
	a.changeTheme(false, true)
	if got := a.background(); got != look.Dark.Background {
		t.Errorf("the dark background is %06x", got)
	}
	a.changeTheme(true, true)
	if got := a.background(); got != look.Light.Background {
		t.Errorf("the background is %06x after going back", got)
	}
}

func TestTheStatusIconFollowsTheTaskbar(t *testing.T) {
	a := open(t, true, readyState)
	a.changeTheme(true, true)
	image := func() (handle uintptr) {
		a.visit(func() { handle = a.tray.status.image })
		return handle
	}
	before := image()
	a.changeTheme(true, false)
	if image() == before {
		t.Error("the icon keeps its colour on a dark taskbar")
	}
	if got := a.background(); got != look.Light.Background {
		t.Errorf("the taskbar's theme changes the window to %06x", got)
	}
}

func TestATypedAddressSurvivesAThemeChange(t *testing.T) {
	a := open(t, false, askingState)
	a.changeTheme(true, true)
	a.expectFocus("field ")
	a.write("desk.example.com")
	a.changeTheme(false, true)
	a.expectFocus("field desk.example.com")
}

func TestHighContrastUsesTheSystemColors(t *testing.T) {
	system := look.SystemColors{Window: 0x000000, WindowText: 0xffffff, Highlight: 0x1aebff}
	shown := contrastTheme(system)
	if !shown.plain || shown.dark || !shown.palette.HidesPicture || shown.palette.Background != system.Window {
		t.Errorf("theme %+v", shown)
	}
	if shown.status.Mark != system.WindowText {
		t.Errorf("the status icon is %06x", shown.status.Mark)
	}
}

func TestSystemColorsKeepTheirChannels(t *testing.T) {
	if got := systemColor(0x5f3bf5); got != 0xf53b5f {
		t.Errorf("violet is %06x", got)
	}
	if got := fromSystemColor(0xf53b5f); got != 0x5f3bf5 {
		t.Errorf("violet comes back as %06x", got)
	}
}
