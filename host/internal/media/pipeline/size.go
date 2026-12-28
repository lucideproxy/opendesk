package pipeline

import (
	"math"

	"github.com/lucideproxy/opendesk/host/internal/media"
)

const longestEncodedSide = 4096

func Fit(native, limit media.Size, largestArea int) media.Size {
	width, height := float64(native.Width), float64(native.Height)
	scale := min(1, longestEncodedSide/width, longestEncodedSide/height, math.Sqrt(float64(largestArea)/(width*height)))
	limit = turnedLike(native, limit)
	if limit.Width > 0 {
		scale = min(scale, float64(limit.Width)/width)
	}
	if limit.Height > 0 {
		scale = min(scale, float64(limit.Height)/height)
	}
	return media.Size{Width: evenPixels(width * scale), Height: evenPixels(height * scale)}
}

func turnedLike(native, limit media.Size) media.Size {
	if native.Height > native.Width && limit.Width > limit.Height && limit.Height > 0 {
		return media.Size{Width: limit.Height, Height: limit.Width}
	}
	return limit
}

func evenPixels(length float64) int {
	const roundingSlack = 1e-6
	return max(2, int(length+roundingSlack)&^1)
}

func area(size media.Size) int { return size.Width * size.Height }
