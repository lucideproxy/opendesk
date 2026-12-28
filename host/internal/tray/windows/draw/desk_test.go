package draw

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/tray/windows/layout"
	"github.com/lucideproxy/opendesk/host/internal/tray/windows/look"
	"github.com/lucideproxy/opendesk/host/internal/tray/windows/raster"
)

func brandPicture(t *testing.T, name string) image.Image {
	t.Helper()
	file, err := os.Open(filepath.Join("..", "..", "..", "..", "..", "brand", name))
	if err != nil {
		t.Fatal(err)
	}
	picture, err := png.Decode(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	return picture
}

func painted(size image.Point, palette *look.Palette, scale layout.Scale, shown Backdrop) raster.Canvas {
	canvas := raster.New(size)
	Brush{Scale: scale, Palette: palette}.Backdrop(canvas, shown)
	return canvas
}

func TestTheDeskMatchesTheBrandPictures(t *testing.T) {
	size := image.Pt(deskWidth*3, deskHeight*3)
	for name, awake := range map[string]bool{"desk.png": true, "deskAsleep.png": false} {
		picture := brandPicture(t, name)
		canvas := painted(size, look.Dark, 1, Backdrop{Ground: 0x123456, Parts: []layout.Part{
			{Kind: layout.KindPicture, Area: image.Rectangle{Max: size}, On: awake},
		}})
		for y := range size.Y {
			for x := range size.X {
				want := raster.Color(0x123456)
				if shown := color.NRGBAModel.Convert(picture.At(x/3, y/3)).(color.NRGBA); shown.A > 0 {
					want = raster.Color(shown.R)<<16 | raster.Color(shown.G)<<8 | raster.Color(shown.B)
				}
				if got := canvas.At(x, y); got != want {
					t.Fatalf("%s: %d,%d is %06x, want %06x", name, x, y, got, want)
				}
			}
		}
	}
}

func TestTheDeskIsCutAtWholePixelsAndCentred(t *testing.T) {
	for _, test := range []struct {
		scale layout.Scale
		pixel int
	}{{1, 3}, {1.25, 4}, {1.5, 5}, {1.75, 6}, {2, 6}, {2.25, 7}, {2.5, 8}, {3, 9}} {
		size := image.Pt(test.scale.Pixels(420), test.scale.Pixels(144))
		canvas := painted(size, look.Light, test.scale, Backdrop{Ground: 0, Parts: []layout.Part{
			{Kind: layout.KindPicture, Area: image.Rectangle{Max: size}, On: true},
		}})
		for y := range size.Y {
			for x := range size.X {
				if canvas.At(x, y) != canvas.At(x-x%test.pixel, y-y%test.pixel) {
					t.Fatalf("at %v pixel %d,%d isn't part of a %d pixel square", test.scale, x, y, test.pixel)
				}
			}
		}
	}
}
