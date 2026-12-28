package shapes

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"math"
)

type Point struct{ X, Y float64 }

type Look struct {
	Width, Height float64
	Hotspot       Point
	Pixels        Bitmap
}

func NewLook() *Look { return &Look{Pixels: NewBitmap(MaxPixelSide, MaxPixelSide)} }

func (l *Look) Buffer() []byte { return l.Pixels.Data[:cap(l.Pixels.Data)] }

func (l *Look) equal(other *Look) bool {
	return l.Width == other.Width && l.Height == other.Height && l.Hotspot == other.Hotspot &&
		l.Pixels.Width == other.Pixels.Width && l.Pixels.Height == other.Pixels.Height &&
		bytes.Equal(l.Pixels.Data, other.Pixels.Data)
}

type fingerprint [sha256.Size]byte

func (l *Look) fingerprint() fingerprint {
	var header []byte
	for _, length := range []float64{l.Width, l.Height, l.Hotspot.X, l.Hotspot.Y} {
		header = binary.BigEndian.AppendUint64(header, math.Float64bits(length))
	}
	header = binary.BigEndian.AppendUint32(header, uint32(l.Pixels.Width))
	header = binary.BigEndian.AppendUint32(header, uint32(l.Pixels.Height))
	digest := sha256.New()
	digest.Write(header)
	digest.Write(l.Pixels.Data)
	return fingerprint(digest.Sum(nil))
}
