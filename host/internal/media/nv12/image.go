package nv12

import "github.com/lucideproxy/opendesk/host/internal/media"

const subsampling = 2

type Image struct {
	Size media.Size
	Data []byte
}

func NewImage(size media.Size) *Image {
	image := &Image{Size: size, Data: make([]byte, Length(size))}
	image.Blank()
	return image
}

func Length(size media.Size) int { return size.Width * Rows(size) }

func Rows(size media.Size) int { return size.Height + size.Height/subsampling }

func (i *Image) CopyFrom(pixels []byte, stride int) {
	for row := range Rows(i.Size) {
		copy(i.luma(row), pixels[row*stride:])
	}
}

func (i *Image) Blank() {
	const black, neutral = 16, 128
	luma := i.Size.Width * i.Size.Height
	for index := range i.Data {
		if index < luma {
			i.Data[index] = black
		} else {
			i.Data[index] = neutral
		}
	}
}

func (i *Image) luma(row int) []byte {
	return i.Data[row*i.Size.Width:][:i.Size.Width]
}

func (i *Image) chroma(row int) []byte {
	return i.luma(i.Size.Height + row)
}
