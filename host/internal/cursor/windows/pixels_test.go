//go:build windows

package windows

import (
	"errors"
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/cursor/shapes"
)

func row(colors ...[4]byte) pixels {
	p := pixels{width: len(colors), height: 1}
	for _, color := range colors {
		p.bgra = append(p.bgra, color[:]...)
	}
	return p
}

func stacked(rows ...pixels) pixels {
	p := pixels{width: rows[0].width, height: len(rows)}
	for _, r := range rows {
		p.bgra = append(p.bgra, r.bgra...)
	}
	return p
}

var (
	zero = [4]byte{}
	one  = [4]byte{255, 255, 255, 0}
)

func lookOf(t *testing.T, image cursorImage, scale float64) *shapes.Look {
	t.Helper()
	look := shapes.NewLook()
	if err := image.look(scale, look); err != nil {
		t.Fatal(err)
	}
	return look
}

func at(l *shapes.Look, x, y int) rgba {
	offset := (y*l.Pixels.Width + x) * shapes.BytesPerPixel
	return rgba(l.Pixels.Data[offset : offset+4])
}

func expect(t *testing.T, l *shapes.Look, y int, want ...rgba) {
	t.Helper()
	for x, color := range want {
		if got := at(l, x, y); got != color {
			t.Errorf("pixel %d,%d is %v, want %v", x, y, got, color)
		}
	}
}

func TestAlphaCursorsArePremultipliedAndReordered(t *testing.T) {
	look := lookOf(t, cursorImage{
		mask:  row(zero, zero),
		color: row([4]byte{0, 100, 200, 128}, [4]byte{9, 9, 9, 0}),
	}, 1)
	expect(t, look, 0, rgba{100, 50, 0, 128}, rgba{})
}

func TestOlderColorCursorsUseTheirMask(t *testing.T) {
	look := lookOf(t, cursorImage{
		mask:  row(zero, one, zero),
		color: row([4]byte{1, 2, 3, 0}, zero, zero),
	}, 1)
	if look.Pixels.Width != 3 {
		t.Fatalf("width %d", look.Pixels.Width)
	}
	expect(t, look, 0, rgba{3, 2, 1, 255}, rgba{}, black)
}

func TestMonochromeCursorsAreBlackWhiteOrClear(t *testing.T) {
	look := lookOf(t, cursorImage{mask: stacked(row(zero, zero, one), row(zero, one, zero))}, 1)
	if look.Pixels.Width != 3 || look.Pixels.Height != 1 {
		t.Fatalf("%dx%d", look.Pixels.Width, look.Pixels.Height)
	}
	expect(t, look, 0, black, white, rgba{})
}

func TestInvertingPixelsAreBlackWithAWhiteEdge(t *testing.T) {
	image := cursorImage{mask: stacked(row(one), row(one)), hotspotX: 0, hotspotY: 0}
	look := lookOf(t, image, 1)
	if look.Pixels.Width != 3 || look.Pixels.Height != 3 {
		t.Fatalf("%dx%d", look.Pixels.Width, look.Pixels.Height)
	}
	expect(t, look, 0, white, white, white)
	expect(t, look, 1, white, black, white)
	expect(t, look, 2, white, white, white)
	if look.Width != 3 || look.Height != 3 || look.Hotspot != (shapes.Point{X: 1, Y: 1}) {
		t.Errorf("size %vx%v hotspot %+v", look.Width, look.Height, look.Hotspot)
	}
}

func TestSmallCursorsAreUnscaledAndLargerOnesFollowTheDisplay(t *testing.T) {
	for _, test := range []struct {
		side    int
		scale   float64
		points  float64
		hotspot float64
	}{
		{32, 1, 32, 8}, {32, 1.5, 32, 8}, {32, 2, 32, 8},
		{48, 1, 48, 12}, {48, 1.5, 32, 8}, {48, 2, 24, 6},
		{64, 1, 64, 16}, {64, 1.5, 64 / 1.5, 16 / 1.5}, {64, 2, 32, 8},
	} {
		color := pixels{bgra: make([]byte, test.side*test.side*4), width: test.side, height: test.side}
		color.bgra[3] = 255
		image := cursorImage{mask: color, color: color, hotspotX: test.side / 4, hotspotY: test.side / 4}
		look := lookOf(t, image, test.scale)
		if look.Width != test.points || look.Height != test.points ||
			look.Hotspot != (shapes.Point{X: test.hotspot, Y: test.hotspot}) {
			t.Errorf("%d pixels at %v: %vx%v hotspot %+v", test.side, test.scale, look.Width, look.Height, look.Hotspot)
		}
	}
}

func TestAnOutlineDoesNotMakeASmallCursorCountAsScaled(t *testing.T) {
	mask := pixels{bgra: make([]byte, 32*64*4), width: 32, height: 64}
	for index := range mask.bgra {
		mask.bgra[index] = 255
	}
	look := lookOf(t, cursorImage{mask: mask}, 2)
	if look.Width != 34 || look.Height != 34 || look.Pixels.Width != 34 {
		t.Errorf("%vx%v points, %d pixels", look.Width, look.Height, look.Pixels.Width)
	}
}

func TestMalformedBitmapsAreRefused(t *testing.T) {
	for name, image := range map[string]cursorImage{
		"odd monochrome": {mask: row(zero)},
		"short mask":     {mask: row(zero), color: row(zero, zero)},
	} {
		if err := image.look(1, shapes.NewLook()); !errors.Is(err, errUnreadable) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
