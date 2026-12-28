package bgra

import (
	"unsafe"

	"github.com/lucideproxy/opendesk/host/internal/media"
)

const PixelBytes = 4

type Bitmap struct {
	Size   media.Size
	Stride int
	Pixels []byte
}

func New(size media.Size) Bitmap {
	stride := size.Width * PixelBytes
	return Bitmap{Size: size, Stride: stride, Pixels: make([]byte, stride*size.Height)}
}

func (b Bitmap) Row(y int) []uint32 {
	return b.words()[y*b.Stride/PixelBytes:][:b.Size.Width]
}

func (b Bitmap) CopyTo(target Bitmap) {
	for y := range min(b.Size.Height, target.Size.Height) {
		copy(target.Row(y), b.Row(y))
	}
}

func (b Bitmap) words() []uint32 {
	return unsafe.Slice((*uint32)(unsafe.Pointer(unsafe.SliceData(b.Pixels))), len(b.Pixels)/PixelBytes)
}
