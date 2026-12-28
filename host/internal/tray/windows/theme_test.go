//go:build windows

package windows

import (
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/tray/windows/look"
	"github.com/lucideproxy/opendesk/host/internal/tray/windows/raster"
	"golang.org/x/sys/windows/registry"
)

func setWindowsTheme(t *testing.T, setting string, light uint32) {
	t.Helper()
	key, _, err := registry.CreateKey(registry.CURRENT_USER, personalizationKey, registry.ALL_ACCESS)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = key.DeleteValue(setting)
		_ = key.Close()
	})
	if err := key.SetDWordValue(setting, light); err != nil {
		t.Fatal(err)
	}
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
	if got := a.background(); got != look.Light.Background {
		t.Errorf("the light background is %06x", got)
	}
	setWindowsTheme(t, "AppsUseLightTheme", 0)
	call(sendMessage, a.host, wmSettingChange, 0, 0)
	if got := a.background(); got != look.Dark.Background {
		t.Errorf("the dark background is %06x", got)
	}
	setWindowsTheme(t, "AppsUseLightTheme", 1)
	call(sendMessage, a.host, wmSettingChange, 0, 0)
	if got := a.background(); got != look.Light.Background {
		t.Errorf("the background is %06x after going back", got)
	}
}

func TestTheStatusIconFollowsTheTaskbar(t *testing.T) {
	a := open(t, true, readyState)
	image := func() (handle uintptr) {
		a.visit(func() { handle = a.tray.status.image })
		return handle
	}
	before := image()
	setWindowsTheme(t, "SystemUsesLightTheme", 0)
	call(sendMessage, a.host, wmSettingChange, 0, 0)
	if image() == before {
		t.Error("the icon keeps its colour on a dark taskbar")
	}
	if got := a.background(); got != look.Light.Background {
		t.Errorf("the taskbar's theme changes the window to %06x", got)
	}
}

func TestATypedAddressSurvivesAThemeChange(t *testing.T) {
	a := open(t, false, askingState)
	a.expectFocus("field ")
	a.write("desk.example.com")
	setWindowsTheme(t, "AppsUseLightTheme", 0)
	call(sendMessage, a.host, wmSettingChange, 0, 0)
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
