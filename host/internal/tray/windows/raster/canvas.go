package raster

import (
	"image"
	"math"
)

type Canvas struct {
	Pixels []uint32
	Size   image.Point
}

func New(size image.Point) Canvas {
	return Canvas{Pixels: make([]uint32, size.X*size.Y), Size: size}
}

func (c Canvas) Bounds() image.Rectangle { return image.Rectangle{Max: c.Size} }

func (c Canvas) At(x, y int) Color { return Color(c.Pixels[y*c.Size.X+x] &^ opaque) }

func (c Canvas) row(y, from, to int) []uint32 {
	start := y * c.Size.X
	return c.Pixels[start+from : start+to]
}

func (c Canvas) Fill(area image.Rectangle, color Color) {
	area = area.Intersect(c.Bounds())
	for y := area.Min.Y; y < area.Max.Y; y++ {
		line := c.row(y, area.Min.X, area.Max.X)
		for x := range line {
			line[x] = uint32(color) | opaque
		}
	}
}

func (c Canvas) FillRounded(area image.Rectangle, radius float64, color Color) {
	corner := min(int(math.Ceil(radius)), (area.Dy()+1)/2)
	c.Fill(image.Rect(area.Min.X, area.Min.Y+corner, area.Max.X, area.Max.Y-corner), color)
	shape := Rounded(area, radius)
	c.Draw(image.Rect(area.Min.X, area.Min.Y, area.Max.X, area.Min.Y+corner), shape, color)
	c.Draw(image.Rect(area.Min.X, max(area.Max.Y-corner, area.Min.Y+corner), area.Max.X, area.Max.Y), shape, color)
}

func (c Canvas) Draw(area image.Rectangle, shape Shape, color Color) {
	area = area.Intersect(c.Bounds())
	for y := area.Min.Y; y < area.Max.Y; y++ {
		line := c.row(y, area.Min.X, area.Max.X)
		for index := range line {
			share := shape.coverage(area.Min.X+index, y)
			if share > 0 {
				line[index] = uint32(color.Over(Color(line[index]&^opaque), share)) | opaque
			}
		}
	}
}
