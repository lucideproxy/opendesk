package draw

import (
	"image"

	"github.com/lucideproxy/opendesk/host/internal/tray/windows/layout"
	"github.com/lucideproxy/opendesk/host/internal/tray/windows/look"
	"github.com/lucideproxy/opendesk/host/internal/tray/windows/raster"
)

const monitorGrid = 24

func (b Brush) monitor(canvas raster.Canvas, area image.Rectangle) {
	grid, color := layout.Scale(float64(area.Dx())/monitorGrid), b.Palette.Ink(look.InkMuted)
	stroke := max(1, grid.Pixels(2))
	screen := image.Rect(grid.Pixels(1), grid.Pixels(2), grid.Pixels(23), grid.Pixels(18)).Add(area.Min)
	canvas.Draw(screen, raster.Rounded(screen, 3*float64(grid)).Hollow(float64(stroke)), color)
	left, foot := (screen.Min.X+screen.Max.X-stroke)/2, area.Min.Y+grid.Pixels(20)
	canvas.Fill(image.Rect(left, screen.Max.Y, left+stroke, foot), color)
	canvas.FillRounded(image.Rect(area.Min.X+grid.Pixels(7), foot, area.Min.X+grid.Pixels(17), foot+stroke), float64(stroke)/2, color)
}
