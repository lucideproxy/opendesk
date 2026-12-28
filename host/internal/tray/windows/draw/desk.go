package draw

import (
	"bytes"
	_ "embed"
	"image"
	"image/color"
	"image/png"
	"slices"
	"sync"

	"github.com/lucideproxy/opendesk/host/internal/tray/windows/look"
	"github.com/lucideproxy/opendesk/host/internal/tray/windows/raster"
)

const (
	deskWidth  = 140
	deskHeight = 48
	clear      = 0
)

type steps [deskHeight][deskWidth]int

//go:embed desk.png
var deskFile []byte

var readDesk = sync.OnceValue(func() (read steps) {
	picture, err := png.Decode(bytes.NewReader(deskFile))
	if err != nil {
		return read
	}
	for y := range read {
		for x := range read[y] {
			if shown := color.NRGBAModel.Convert(picture.At(x, y)).(color.NRGBA); shown.A > 0 {
				step := raster.Color(shown.R)<<16 | raster.Color(shown.G)<<8 | raster.Color(shown.B)
				read[y][x] = slices.Index(look.Dark.Awake[:], step) + 1
			}
		}
	}
	return read
})

func (b Brush) desk(canvas raster.Canvas, area image.Rectangle, awake bool) {
	ramp := b.Palette.Asleep
	if awake {
		ramp = b.Palette.Awake
	}
	pixel := (area.Dx() + deskWidth - 1) / deskWidth
	hidden := func(shown, drawn int) int { return (drawn*pixel - shown) / 2 / pixel }
	skipped := image.Pt(hidden(area.Dx(), deskWidth), hidden(area.Dy(), deskHeight))
	for y, row := range readDesk() {
		for x, step := range row {
			if step == clear {
				continue
			}
			corner := area.Min.Add(image.Pt(x, y).Sub(skipped).Mul(pixel))
			canvas.Fill(image.Rectangle{Min: corner, Max: corner.Add(image.Pt(pixel, pixel))}.Intersect(area), ramp[step-1])
		}
	}
}
