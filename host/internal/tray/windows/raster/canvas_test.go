package raster

import (
	"image"
	"testing"
)

const (
	black = Color(0x000000)
	white = Color(0xffffff)
)

func blank(width, height int) Canvas {
	canvas := New(image.Pt(width, height))
	canvas.Fill(canvas.Bounds(), black)
	return canvas
}

func TestColoursBlendByTheirShare(t *testing.T) {
	for _, test := range []struct {
		share float64
		want  Color
	}{{0, 0x204060}, {0.5, 0x90a0b0}, {1, 0xffffff}} {
		if got := white.Over(0x204060, test.share); got != test.want {
			t.Errorf("%v gave %06x, want %06x", test.share, got, test.want)
		}
	}
}

func TestStraightEdgesStaySharpAndCornersAreSmooth(t *testing.T) {
	for _, size := range []image.Point{{40, 20}, {41, 21}, {18, 18}, {7, 7}} {
		canvas := blank(size.X+4, size.Y+4)
		area := image.Rect(2, 2, 2+size.X, 2+size.Y)
		canvas.FillRounded(area, 6, white)
		middle := image.Pt(area.Min.X+size.X/2, area.Min.Y+size.Y/2)
		for _, inside := range []image.Point{
			middle, {area.Min.X, middle.Y}, {area.Max.X - 1, middle.Y}, {middle.X, area.Min.Y}, {middle.X, area.Max.Y - 1},
		} {
			if got := canvas.At(inside.X, inside.Y); got != white {
				t.Errorf("%v: %v is %06x", size, inside, got)
			}
		}
		for x := range canvas.Size.X {
			for y := range canvas.Size.Y {
				if !image.Pt(x, y).In(area) && canvas.At(x, y) != black {
					t.Errorf("%v: painted outside at %d,%d", size, x, y)
				}
			}
		}
		if got := canvas.At(area.Min.X, area.Min.Y); got == white {
			t.Errorf("%v: the corner is square", size)
		}
	}
}

func TestRoundedBoxesAreSymmetrical(t *testing.T) {
	for _, size := range []image.Point{{31, 23}, {40, 6}, {8, 8}, {3, 30}} {
		canvas := blank(size.X, size.Y)
		canvas.FillRounded(canvas.Bounds(), 8, white)
		for y := range size.Y {
			for x := range size.X {
				if canvas.At(x, y) != canvas.At(size.X-1-x, y) || canvas.At(x, y) != canvas.At(x, size.Y-1-y) {
					t.Fatalf("%v: %d,%d differs from its mirror", size, x, y)
				}
			}
		}
	}
}

func TestAHollowShapeLeavesItsMiddleAlone(t *testing.T) {
	canvas := blank(20, 20)
	canvas.Draw(canvas.Bounds(), Rounded(canvas.Bounds(), 0).Hollow(2), white)
	for at, want := range map[image.Point]Color{
		{0, 10}: white, {1, 10}: white, {2, 10}: black, {10, 10}: black, {17, 10}: black, {18, 10}: white, {19, 10}: white,
	} {
		if got := canvas.At(at.X, at.Y); got != want {
			t.Errorf("%v is %06x, want %06x", at, got, want)
		}
	}
}

func TestDrawingOutsideTheCanvasIsIgnored(t *testing.T) {
	canvas := blank(4, 4)
	canvas.Fill(image.Rect(-5, -5, 2, 2), white)
	canvas.FillRounded(image.Rect(2, 2, 40, 40), 1, white)
	canvas.Draw(image.Rect(50, 50, 60, 60), Rounded(image.Rect(50, 50, 60, 60), 2), white)
	if canvas.At(1, 1) != white || canvas.At(3, 3) != white || canvas.At(3, 0) != black {
		t.Error("the part inside the canvas is wrong")
	}
}
