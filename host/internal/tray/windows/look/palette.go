package look

import (
	"github.com/lucideproxy/opendesk/host/internal/tray/panel"
	"github.com/lucideproxy/opendesk/host/internal/tray/windows/raster"
)

type Ink int

const (
	InkText Ink = iota
	InkMuted
	InkDanger
	InkIdle
	InkGood
	InkWarn
	inkCount
)

type Touch int

const (
	Resting Touch = iota
	Hovered
	Pressed
	Disabled
	touchCount
)

type Surface struct{ Fill, Border, Text raster.Color }

type Reactions [touchCount]Surface

type Ramp [7]raster.Color

type Palette struct {
	Background, Card, Border raster.Color
	Box, BoxBorder, BoxFocus raster.Color
	Ring                     raster.Color
	Awake, Asleep            Ramp
	HidesPicture             bool

	inks                    [inkCount]raster.Color
	plain, primary, danger  Reactions
	switchedOn, switchedOff Reactions
}

func (p *Palette) Ink(chosen Ink) raster.Color { return p.inks[chosen] }

func (p *Palette) Button(style panel.Style, touch Touch) Surface {
	switch style {
	case panel.StylePrimary:
		return p.primary[touch]
	case panel.StyleDanger:
		return p.danger[touch]
	default:
		return p.plain[touch]
	}
}

func (p *Palette) Switch(on bool, touch Touch) Surface {
	if on {
		return p.switchedOn[touch]
	}
	return p.switchedOff[touch]
}
