package bgra

import (
	"errors"
	"fmt"

	"github.com/lucideproxy/opendesk/host/internal/media"
)

const (
	PointerMonochrome = 1
	PointerColor      = 2
	PointerMasked     = 4

	opaque       = 0xff000000
	colorBits    = 0x00ffffff
	alphaShift   = 24
	largestShape = 1024
	byteBits     = 8
)

var errPointerShape = errors.New("the pointer has an unknown shape")

type PointerLayout struct {
	Kind          int
	Width, Height int
	Stride        int
}

type Pointer struct {
	size   media.Size
	colors []uint32
	flips  []uint32
}

func NewPointer(layout PointerLayout, data []byte) (*Pointer, error) {
	rowBytes, rows, height := layout.Width*PixelBytes, layout.Height, layout.Height
	if layout.Kind == PointerMonochrome {
		rowBytes, height = (layout.Width+byteBits-1)/byteBits, layout.Height/2
	}
	fits := layout.Width > 0 && height > 0 && layout.Width <= largestShape && height <= largestShape &&
		layout.Stride >= rowBytes && layout.Stride%alignment(layout.Kind) == 0 &&
		len(data) >= layout.Stride*(rows-1)+rowBytes
	if !fits {
		return nil, fmt.Errorf("%w: kind %d with %dx%d pixels in %d bytes",
			errPointerShape, layout.Kind, layout.Width, layout.Height, len(data))
	}
	made := &Pointer{size: media.Size{Width: layout.Width, Height: height}}
	made.colors, made.flips = make([]uint32, layout.Width*height), make([]uint32, layout.Width*height)
	switch layout.Kind {
	case PointerMonochrome:
		made.readMonochrome(layout.Stride, data)
	case PointerColor, PointerMasked:
		made.readColors(layout, data)
	default:
		return nil, fmt.Errorf("%w: kind %d", errPointerShape, layout.Kind)
	}
	return made, nil
}

func alignment(kind int) int {
	if kind == PointerMonochrome {
		return 1
	}
	return PixelBytes
}

func (p *Pointer) readMonochrome(stride int, data []byte) {
	bit := func(x, y int) bool { return data[y*stride+x/byteBits]&(0x80>>(x%byteBits)) != 0 }
	for y := range p.size.Height {
		for x := range p.size.Width {
			index := y*p.size.Width + x
			transparent, inverted := bit(x, y), bit(x, y+p.size.Height)
			switch {
			case transparent && inverted:
				p.flips[index] = colorBits
			case inverted:
				p.colors[index] = opaque | colorBits
			case !transparent:
				p.colors[index] = opaque
			}
		}
	}
}

func (p *Pointer) readColors(layout PointerLayout, data []byte) {
	shape := Bitmap{Size: p.size, Stride: layout.Stride, Pixels: data}
	for y := range p.size.Height {
		for x, pixel := range shape.Row(y) {
			index := y*p.size.Width + x
			switch {
			case layout.Kind == PointerColor:
				p.colors[index] = pixel
			case pixel&opaque != 0:
				p.flips[index] = pixel & colorBits
			default:
				p.colors[index] = pixel | opaque
			}
		}
	}
}

func (p *Pointer) At(x, y int) Area { return Area{X: x, Y: y, Size: p.size} }

func (p *Pointer) Draw(onto Bitmap, x, y int) {
	visible := p.At(x, y).Within(onto.Size)
	if visible.Empty() {
		return
	}
	for row := visible.Y; row < visible.Y+visible.Size.Height; row++ {
		target := onto.Row(row)[visible.X:][:visible.Size.Width]
		first := (row-y)*p.size.Width + visible.X - x
		for column, below := range target {
			target[column] = blend(below, p.colors[first+column]) ^ p.flips[first+column]
		}
	}
}

func blend(below, above uint32) uint32 {
	alpha := above >> alphaShift
	switch alpha {
	case 0:
		return below
	case 0xff:
		return above
	}
	var mixed uint32 = opaque
	for shift := 0; shift < alphaShift; shift += byteBits {
		under, over := below>>shift&0xff, above>>shift&0xff
		mixed |= ((over*alpha + under*(0xff-alpha) + 0x7f) / 0xff) << shift
	}
	return mixed
}
