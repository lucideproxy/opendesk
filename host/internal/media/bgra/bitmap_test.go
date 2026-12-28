package bgra

import (
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/media"
)

func numbered(size media.Size, stride int) Bitmap {
	made := Bitmap{Size: size, Stride: stride, Pixels: make([]byte, stride*size.Height)}
	for y := range size.Height {
		for x := range size.Width {
			made.Row(y)[x] = uint32(y<<16 | x)
		}
	}
	return made
}

func TestTurningMovesEveryPixelClockwise(t *testing.T) {
	size := media.Size{Width: 70, Height: 45}
	source := numbered(size, size.Width*PixelBytes+20)
	cases := map[string]struct {
		turns int
		from  func(x, y int) (int, int)
	}{
		"not at all":     {0, func(x, y int) (int, int) { return x, y }},
		"a quarter":      {1, func(x, y int) (int, int) { return y, size.Height - 1 - x }},
		"half":           {2, func(x, y int) (int, int) { return size.Width - 1 - x, size.Height - 1 - y }},
		"three quarters": {3, func(x, y int) (int, int) { return size.Width - 1 - y, x }},
		"backwards":      {-1, func(x, y int) (int, int) { return size.Width - 1 - y, x }},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			target := New(Turned(size, test.turns))
			source.Turn(target, test.turns)
			for y := range target.Size.Height {
				for x := range target.Size.Width {
					fromX, fromY := test.from(x, y)
					if got, want := target.Row(y)[x], source.Row(fromY)[fromX]; got != want {
						t.Fatalf("pixel %d,%d is %x, want %x", x, y, got, want)
					}
				}
			}
		})
	}
}

func TestAnAreaTurnsWithItsPicture(t *testing.T) {
	bounds := media.Size{Width: 40, Height: 30}
	area := Area{X: 5, Y: 3, Size: media.Size{Width: 8, Height: 6}}
	source := New(bounds)
	for y := range area.Size.Height {
		for x := range area.Size.Width {
			source.Row(area.Y + y)[area.X+x] = 1
		}
	}
	for turns := range 4 {
		target := New(Turned(bounds, turns))
		source.Turn(target, turns)
		turned := area.Turned(bounds, turns)
		for y := range target.Size.Height {
			for x := range target.Size.Width {
				inside := x >= turned.X && x < turned.X+turned.Size.Width && y >= turned.Y && y < turned.Y+turned.Size.Height
				if inside != (target.Row(y)[x] == 1) {
					t.Fatalf("after %d turns the area is %+v, but pixel %d,%d disagrees", turns, turned, x, y)
				}
			}
		}
		if back := turned.Turned(target.Size, -turns); back != area {
			t.Fatalf("turning back gives %+v, want %+v", back, area)
		}
	}
}

func BenchmarkTurn(b *testing.B) {
	size := media.Size{Width: 1920, Height: 1080}
	source, target := New(size), New(Turned(size, 1))
	for b.Loop() {
		source.Turn(target, 1)
	}
}
