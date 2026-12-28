package look

import "github.com/lucideproxy/opendesk/host/internal/tray/windows/raster"

type SystemColors struct {
	Window, WindowText       raster.Color
	Button, ButtonText       raster.Color
	Highlight, HighlightText raster.Color
	GrayText                 raster.Color
}

func Contrast(system SystemColors) *Palette {
	outlined := func(color raster.Color) Surface { return Surface{Fill: system.Button, Border: color, Text: color} }
	selected := Surface{Fill: system.Highlight, Border: system.Highlight, Text: system.HighlightText}
	reversed := Surface{Fill: system.HighlightText, Border: system.Highlight, Text: system.Highlight}
	plain := Reactions{
		Resting: outlined(system.ButtonText), Hovered: selected, Pressed: selected, Disabled: outlined(system.GrayText),
	}
	filled := Reactions{Resting: selected, Hovered: reversed, Pressed: reversed, Disabled: outlined(system.GrayText)}
	return &Palette{
		Background: system.Window, Card: system.Window, Border: system.WindowText,
		Box: system.Window, BoxBorder: system.WindowText, BoxFocus: system.Highlight, Ring: system.WindowText,
		HidesPicture: true,
		inks: [inkCount]raster.Color{
			InkText: system.WindowText, InkMuted: system.WindowText, InkDanger: system.WindowText,
			InkIdle: system.WindowText, InkGood: system.WindowText, InkWarn: system.WindowText,
		},
		plain: plain, primary: filled, danger: plain,
		switchedOn: filled, switchedOff: plain,
	}
}
