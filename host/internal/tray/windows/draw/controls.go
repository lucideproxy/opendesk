package draw

import (
	"image"

	"github.com/lucideproxy/opendesk/host/internal/tray/panel"
	"github.com/lucideproxy/opendesk/host/internal/tray/windows/look"
	"github.com/lucideproxy/opendesk/host/internal/tray/windows/raster"
)

const knobMargin = 2

func (b Brush) Button(canvas raster.Canvas, style panel.Style, touch look.Touch, focused bool) (text raster.Color) {
	shape, surface := b.shape(canvas), b.Palette.Button(style, touch)
	b.box(canvas, shape, b.round(controlRadius), surface.Fill, surface.Border)
	if focused {
		b.ring(canvas, shape, b.round(controlRadius))
	}
	return surface.Text
}

func (b Brush) Switch(canvas raster.Canvas, on bool, touch look.Touch, focused bool) {
	track, surface := b.shape(canvas), b.Palette.Switch(on, touch)
	radius := float64(track.Dy()) / 2
	b.box(canvas, track, radius, surface.Fill, surface.Border)
	knob := track.Inset(b.Pixels(knobMargin))
	if size := knob.Dy(); on {
		knob.Min.X = knob.Max.X - size
	} else {
		knob.Max.X = knob.Min.X + size
	}
	canvas.FillRounded(knob, float64(knob.Dy())/2, surface.Text)
	if focused {
		b.ring(canvas, track, radius)
	}
}

func (b Brush) shape(canvas raster.Canvas) image.Rectangle {
	canvas.Fill(canvas.Bounds(), b.Palette.Card)
	return canvas.Bounds().Inset(b.RingRoom())
}
