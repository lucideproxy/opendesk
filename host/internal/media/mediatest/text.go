package mediatest

import (
	"math"

	"github.com/lucideproxy/opendesk/host/internal/media"
)

const (
	blackLuma = 16
	whiteLuma = 235
)

func TextPicture(size media.Size) (luma []byte, draw func(pixels []byte, stride int)) {
	const glyph = 3
	luma = make([]byte, size.Width*size.Height)
	for y := range size.Height {
		for x := range size.Width {
			seed := uint32(x/glyph)*2654435761 ^ uint32(y/glyph)*2246822519
			seed ^= seed >> 15
			seed *= 3266489917
			luma[y*size.Width+x] = whiteLuma
			if y/glyph%6 < 4 && seed>>28 < 5 {
				luma[y*size.Width+x] = blackLuma
			}
		}
	}
	return luma, func(pixels []byte, stride int) {
		for y := range size.Height {
			for x := range size.Width {
				shade := byte(255)
				if luma[y*size.Width+x] == blackLuma {
					shade = 0
				}
				offset := y*stride + 4*x
				pixels[offset], pixels[offset+1], pixels[offset+2], pixels[offset+3] = shade, shade, shade, 255
			}
		}
	}
}

func SignalToNoise(want, got []byte) float64 {
	const lumaRange = whiteLuma - blackLuma
	var squares float64
	for index := range want {
		difference := float64(want[index]) - float64(got[index])
		squares += difference * difference
	}
	return 10 * math.Log10(lumaRange*lumaRange*float64(len(want))/squares)
}
