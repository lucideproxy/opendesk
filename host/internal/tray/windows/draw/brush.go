package draw

import (
	"image"

	"github.com/lucideproxy/opendesk/host/internal/tray/windows/layout"
	"github.com/lucideproxy/opendesk/host/internal/tray/windows/look"
	"github.com/lucideproxy/opendesk/host/internal/tray/windows/raster"
)

const (
	cardRadius    = 8
	controlRadius = 6
	ringGap       = 1
	ringThickness = 2
)

type Brush struct {
	layout.Scale
	Palette *look.Palette
}

func (b Brush) RingRoom() int { return b.Pixels(ringGap) + b.Pixels(ringThickness) }

func (b Brush) box(canvas raster.Canvas, area image.Rectangle, radius float64, fill, border raster.Color) {
	canvas.FillRounded(area, radius, border)
	if line := b.Hairline(); fill != border {
		canvas.FillRounded(area.Inset(line), max(radius-float64(line), 0), fill)
	}
}

func (b Brush) ring(canvas raster.Canvas, shape image.Rectangle, radius float64) {
	room := b.RingRoom()
	area := shape.Inset(-room)
	outline := raster.Rounded(area, radius+float64(room)).Hollow(float64(b.Pixels(ringThickness)))
	canvas.Draw(area, outline, b.Palette.Ring)
}

func (b Brush) round(units float64) float64 { return units * float64(b.Scale) }
