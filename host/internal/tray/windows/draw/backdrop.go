package draw

import (
	"image"

	"github.com/lucideproxy/opendesk/host/internal/tray/windows/layout"
	"github.com/lucideproxy/opendesk/host/internal/tray/windows/raster"
)

type Backdrop struct {
	Parts  []layout.Part
	Ground raster.Color
	Scroll int
	Typing bool
}

func (b Brush) Backdrop(canvas raster.Canvas, shown Backdrop) {
	canvas.Fill(canvas.Bounds(), shown.Ground)
	for index, part := range shown.Parts {
		area := part.Area.Sub(image.Pt(0, shown.Scroll))
		if !area.Overlaps(canvas.Bounds()) {
			continue
		}
		switch part.Kind {
		case layout.KindPicture:
			b.desk(canvas, area, part.On)
		case layout.KindCard:
			b.box(canvas, area, b.round(cardRadius), b.Palette.Card, b.Palette.Border)
		case layout.KindDivider:
			canvas.Fill(area, b.Palette.Border)
		case layout.KindMonitor:
			b.monitor(canvas, area)
		case layout.KindDot:
			canvas.FillRounded(area, float64(area.Dx())/2, b.Palette.Ink(part.Ink))
		case layout.KindBox:
			border := b.Palette.BoxBorder
			if shown.Typing && shown.Parts[index+1].Kind == layout.KindField {
				border = b.Palette.BoxFocus
			}
			b.box(canvas, area, b.round(controlRadius), b.Palette.Box, border)
		}
	}
}
