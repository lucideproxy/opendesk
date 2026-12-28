package look

import (
	"math"
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/tray/panel"
	"github.com/lucideproxy/opendesk/host/internal/tray/windows/raster"
)

const (
	readable = 4.5
	visible  = 3.0
)

func luminance(color raster.Color) float64 {
	channel := func(shift uint) float64 {
		value := float64(color>>shift&0xff) / 255
		if value <= 0.04045 {
			return value / 12.92
		}
		return math.Pow((value+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(16) + 0.7152*channel(8) + 0.0722*channel(0)
}

func contrast(a, b raster.Color) float64 {
	lighter, darker := max(luminance(a), luminance(b)), min(luminance(a), luminance(b))
	return (lighter + 0.05) / (darker + 0.05)
}

func TestTextIsReadableInEveryTheme(t *testing.T) {
	for name, palette := range map[string]*Palette{"dark": Dark, "light": Light} {
		check := func(part string, front, back raster.Color, least float64) {
			t.Helper()
			if got := contrast(front, back); got < least {
				t.Errorf("%s %s: %06x on %06x has contrast %.2f, want %.1f", name, part, front, back, got, least)
			}
		}
		for _, ink := range []Ink{InkText, InkMuted, InkDanger} {
			check("text", palette.Ink(ink), palette.Card, readable)
			check("title bar", palette.Ink(InkText), palette.Background, readable)
		}
		check("field", palette.Ink(InkText), palette.Box, readable)
		check("placeholder", palette.Ink(InkMuted), palette.Box, readable)
		for _, ink := range []Ink{InkIdle, InkGood, InkWarn} {
			check("status dot", palette.Ink(ink), palette.Card, visible)
		}
		check("focus ring", palette.Ring, palette.Card, visible)
		for _, style := range []panel.Style{panel.StylePlain, panel.StylePrimary, panel.StyleDanger} {
			for _, touch := range []Touch{Resting, Hovered, Pressed} {
				shown := palette.Button(style, touch)
				check(string(style)+" button", shown.Text, shown.Fill, readable)
			}
		}
		for _, on := range []bool{true, false} {
			shown := palette.Switch(on, Resting)
			check("switch", shown.Text, shown.Fill, visible)
		}
	}
}

func TestEveryReactionLooksDifferent(t *testing.T) {
	for name, palette := range map[string]*Palette{"dark": Dark, "light": Light} {
		for _, style := range []panel.Style{panel.StylePlain, panel.StylePrimary, panel.StyleDanger} {
			seen := map[raster.Color]Touch{}
			for touch := Resting; touch < touchCount; touch++ {
				fill := palette.Button(style, touch).Fill
				if other, taken := seen[fill]; taken {
					t.Errorf("%s %s: %d looks like %d", name, style, touch, other)
				}
				seen[fill] = touch
			}
		}
	}
}

func TestHighContrastUsesOnlyTheSystemColours(t *testing.T) {
	system := SystemColors{1, 2, 3, 4, 5, 6, 7}
	palette, allowed := Contrast(system), map[raster.Color]bool{1: true, 2: true, 3: true, 4: true, 5: true, 6: true, 7: true}
	used := []raster.Color{
		palette.Background, palette.Card, palette.Border, palette.Box, palette.BoxBorder, palette.BoxFocus, palette.Ring,
	}
	for ink := InkText; ink < inkCount; ink++ {
		used = append(used, palette.Ink(ink))
	}
	for touch := Resting; touch < touchCount; touch++ {
		for _, shown := range []Surface{
			palette.Button(panel.StylePlain, touch), palette.Button(panel.StylePrimary, touch),
			palette.Button(panel.StyleDanger, touch), palette.Switch(true, touch), palette.Switch(false, touch),
		} {
			used = append(used, shown.Fill, shown.Border, shown.Text)
			if shown.Fill == shown.Text {
				t.Errorf("text %d can't be seen on itself", shown.Text)
			}
		}
	}
	for _, color := range used {
		if !allowed[color] {
			t.Errorf("colour %06x isn't one of the system's", color)
		}
	}
	if !palette.HidesPicture {
		t.Error("the picture ignores the system colours")
	}
}
