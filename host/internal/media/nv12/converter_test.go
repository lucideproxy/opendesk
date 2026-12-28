package nv12

import (
	"fmt"
	"math"
	"math/rand/v2"
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/bgra"
)

type color struct{ red, green, blue float64 }

type bitmap struct {
	size   media.Size
	pixels []color
}

func (b bitmap) at(x, y int) color {
	return b.pixels[min(max(y, 0), b.size.Height-1)*b.size.Width+min(max(x, 0), b.size.Width-1)]
}

func (b bitmap) shown(padding int) bgra.Bitmap {
	stride := b.size.Width*bgra.PixelBytes + padding
	made := bgra.Bitmap{Size: b.size, Stride: stride, Pixels: make([]byte, stride*b.size.Height)}
	for y := range b.size.Height {
		for x := range b.size.Width {
			pixel := b.at(x, y)
			made.Row(y)[x] = 0xff<<24 | uint32(pixel.red)<<16 | uint32(pixel.green)<<8 | uint32(pixel.blue)
		}
	}
	return made
}

func paint(size media.Size, at func(x, y int) color) bitmap {
	made := bitmap{size: size}
	for y := range size.Height {
		for x := range size.Width {
			made.pixels = append(made.pixels, at(x, y))
		}
	}
	return made
}

func (c color) add(other color, weight float64) color {
	return color{c.red + other.red*weight, c.green + other.green*weight, c.blue + other.blue*weight}
}

func resized(source bitmap, to media.Size) bitmap {
	across, down := step(source.size.Width, to.Width), step(source.size.Height, to.Height)
	return paint(to, func(x, y int) color {
		var sum color
		eachCovered(float64(y)*down, down, func(row int, tall float64) {
			eachCovered(float64(x)*across, across, func(column int, wide float64) {
				sum = sum.add(source.at(column, row), tall*wide)
			})
		})
		return sum
	})
}

func step(from, to int) float64 {
	if from == to+1 {
		return 1
	}
	return float64(from) / float64(to)
}

func eachCovered(begin, length float64, visit func(index int, share float64)) {
	for index := int(begin); float64(index) < begin+length-1e-9; index++ {
		covered := math.Min(begin+length, float64(index+1)) - math.Max(begin, float64(index))
		visit(index, covered/length)
	}
}

func (c color) luma() float64 { return 0.2126*c.red + 0.7152*c.green + 0.0722*c.blue }

func reference(shown bitmap) *Image {
	image := NewImage(shown.size)
	for y := range shown.size.Height {
		for x := range shown.size.Width {
			image.luma(y)[x] = byte(math.Round(16 + shown.at(x, y).luma()*219/255))
		}
	}
	for y := 0; y < shown.size.Height; y += 2 {
		for x := 0; x < shown.size.Width; x += 2 {
			var mean color
			for _, row := range []int{y, y + 1} {
				mean = mean.add(shown.at(x-1, row), 0.125).add(shown.at(x, row), 0.25).add(shown.at(x+1, row), 0.125)
			}
			image.chroma(y / 2)[x] = byte(math.Round(128 + (mean.blue-mean.luma())/1.8556*224/255))
			image.chroma(y / 2)[x+1] = byte(math.Round(128 + (mean.red-mean.luma())/1.5748*224/255))
		}
	}
	return image
}

func convert(source bitmap, to media.Size) *Image {
	image := NewImage(to)
	NewConverter(source.size, to).Convert(image, source.shown(32))
	return image
}

func assertClose(t *testing.T, got, want *Image, tolerance int) {
	t.Helper()
	for index := range want.Data {
		if off := int(got.Data[index]) - int(want.Data[index]); off > tolerance || off < -tolerance {
			row, column := index/want.Size.Width, index%want.Size.Width
			t.Fatalf("row %d column %d is %d, want %d", row, column, got.Data[index], want.Data[index])
		}
	}
}

func noise(size media.Size) bitmap {
	random := rand.New(rand.NewPCG(7, 11))
	return paint(size, func(int, int) color {
		return color{float64(random.IntN(256)), float64(random.IntN(256)), float64(random.IntN(256))}
	})
}

func TestStandardColors(t *testing.T) {
	size := media.Size{Width: 4, Height: 4}
	cases := map[string]struct {
		shown     color
		y, cb, cr byte
	}{
		"white": {color{255, 255, 255}, 235, 128, 128},
		"black": {color{0, 0, 0}, 16, 128, 128},
		"red":   {color{255, 0, 0}, 63, 102, 240},
		"green": {color{0, 255, 0}, 172, 42, 26},
		"blue":  {color{0, 0, 255}, 32, 240, 118},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			image := convert(paint(size, func(int, int) color { return test.shown }), size)
			got := [3]byte{image.luma(0)[0], image.chroma(0)[0], image.chroma(0)[1]}
			if got != [3]byte{test.y, test.cb, test.cr} {
				t.Fatalf("converted to %v", got)
			}
		})
	}
}

func TestGraysAreNeverTinted(t *testing.T) {
	size := media.Size{Width: 256, Height: 2}
	image := convert(paint(size, func(x, _ int) color { return color{float64(x), float64(x), float64(x)} }), size)
	for x, value := range image.chroma(0) {
		if value != 128 {
			t.Errorf("gray %d is tinted: %d", x, value)
		}
	}
}

func TestConversionMatchesTheReference(t *testing.T) {
	source := media.Size{Width: 322, Height: 258}
	cases := map[string]media.Size{
		"same size":           source,
		"slightly smaller":    {Width: 300, Height: 240},
		"two thirds":          {Width: 214, Height: 172},
		"exactly half":        {Width: 160, Height: 128},
		"less than half":      {Width: 122, Height: 98},
		"tiny":                {Width: 34, Height: 26},
		"only narrower":       {Width: 200, Height: 258},
		"only lower":          {Width: 322, Height: 200},
		"larger than source":  {Width: 400, Height: 300},
		"odd size cropped":    {Width: 322, Height: 258},
		"distorted on demand": {Width: 100, Height: 256},
	}
	for name, to := range cases {
		t.Run(name, func(t *testing.T) {
			from := source
			if name == "odd size cropped" {
				from = media.Size{Width: 323, Height: 259}
			}
			shown := noise(from)
			tolerance := 1
			if from.Width > to.Width+1 || from.Height > to.Height+1 || from.Width < to.Width {
				tolerance = 2
			}
			assertClose(t, convert(shown, to), reference(resized(shown, to)), tolerance)
		})
	}
}

func TestEveryPixelCountsEqually(t *testing.T) {
	for _, lengths := range [][2]int{{3840, 1920}, {2560, 1786}, {1920, 1366}, {5120, 853}, {1366, 1364}, {7, 100}} {
		from, to := lengths[0], lengths[1]
		made := newAxis(from, to)
		for index := range to {
			start, weights := made.at(index)
			var total uint64
			for _, weight := range weights {
				total += weight
			}
			if total != fullWeight || start < 0 || start+len(weights) > from {
				t.Fatalf("%d to %d: position %d adds up to %d from %d", from, to, index, total, start)
			}
		}
	}
}

func TestAReusedConverterLeavesNoTraces(t *testing.T) {
	from, to := media.Size{Width: 640, Height: 400}, media.Size{Width: 480, Height: 300}
	first, second := noise(from), paint(from, func(x, y int) color { return color{float64(x % 256), float64(y % 256), 9} })
	converter := NewConverter(from, to)
	reused, fresh := NewImage(to), NewImage(to)
	converter.Convert(reused, first.shown(0))
	converter.Convert(reused, second.shown(0))
	NewConverter(from, to).Convert(fresh, second.shown(0))
	assertClose(t, reused, fresh, 0)
}

func TestNewImagesAreBlack(t *testing.T) {
	size := media.Size{Width: 64, Height: 48}
	assertClose(t, NewImage(size), convert(paint(size, func(int, int) color { return color{} }), size), 0)
}

func BenchmarkConvert(b *testing.B) {
	full := media.Size{Width: 1920, Height: 1080}
	for _, from := range []media.Size{full, {Width: 2560, Height: 1440}, {Width: 3840, Height: 2160}} {
		b.Run(fmt.Sprintf("%dx%d", from.Width, from.Height), func(b *testing.B) {
			source := bgra.New(from)
			for index := range source.Pixels {
				source.Pixels[index] = byte(index * 7)
			}
			converter, image := NewConverter(from, full), NewImage(full)
			for b.Loop() {
				converter.Convert(image, source)
			}
		})
	}
}
