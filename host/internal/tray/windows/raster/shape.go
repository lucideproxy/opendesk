package raster

import (
	"image"
	"math"
)

type Shape func(x, y float64) (distance float64)

func Rounded(area image.Rectangle, radius float64) Shape {
	halfWidth, halfHeight := float64(area.Dx())/2, float64(area.Dy())/2
	centerX, centerY := float64(area.Min.X)+halfWidth, float64(area.Min.Y)+halfHeight
	radius = min(radius, halfWidth, halfHeight)
	return func(x, y float64) float64 {
		across := math.Abs(x-centerX) - halfWidth + radius
		down := math.Abs(y-centerY) - halfHeight + radius
		return math.Hypot(max(across, 0), max(down, 0)) + min(max(across, down), 0) - radius
	}
}

func (s Shape) Hollow(thickness float64) Shape {
	return func(x, y float64) float64 { return math.Abs(s(x, y)+thickness/2) - thickness/2 }
}

func (s Shape) coverage(x, y int) float64 {
	return min(max(0.5-s(float64(x)+0.5, float64(y)+0.5), 0), 1)
}
