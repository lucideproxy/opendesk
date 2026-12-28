package shapes

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	"math"

	"github.com/lucideproxy/opendesk/host/internal/cursor"
)

const (
	maxPoints      = 512
	maxBase64Chars = 49152
	shrinkMargin   = 0.95
)

type Scaler func(source Bitmap, width, height int) (Bitmap, error)

func Encode(l *Look, scaler Scaler) (*cursor.Shape, error) {
	picture, err := encodeWithinLimit(l.Pixels, scaler)
	if err != nil {
		return nil, err
	}
	fit := min(1, maxPoints/max(l.Width, l.Height))
	width, height := l.Width*fit, l.Height*fit
	return &cursor.Shape{
		PNG:      picture,
		Width:    width,
		Height:   height,
		HotspotX: min(max(l.Hotspot.X*fit, 0), width),
		HotspotY: min(max(l.Hotspot.Y*fit, 0), height),
	}, nil
}

func encodeWithinLimit(original Bitmap, scaler Scaler) ([]byte, error) {
	pixels, scale := original, 1.0
	for {
		encoded, err := encodePNG(pixels)
		if err != nil {
			return nil, err
		}
		size := base64.StdEncoding.EncodedLen(len(encoded))
		if size <= maxBase64Chars {
			return encoded, nil
		}
		scale *= shrinkMargin * math.Sqrt(maxBase64Chars/float64(size))
		pixels, err = scaler(original, scaledSide(original.Width, scale), scaledSide(original.Height, scale))
		if err != nil {
			return nil, err
		}
	}
}

func scaledSide(side int, scale float64) int { return max(1, int(float64(side)*scale)) }

func encodePNG(pixels Bitmap) ([]byte, error) {
	var encoded bytes.Buffer
	err := png.Encode(&encoded, &image.RGBA{
		Pix:    pixels.Data,
		Stride: pixels.Width * BytesPerPixel,
		Rect:   image.Rect(0, 0, pixels.Width, pixels.Height),
	})
	if err != nil {
		return nil, fmt.Errorf("encode cursor: %w", err)
	}
	return encoded.Bytes(), nil
}
