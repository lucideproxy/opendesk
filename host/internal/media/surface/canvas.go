package surface

import (
	"errors"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/bgra"
	"github.com/lucideproxy/opendesk/host/internal/media/nv12"
	"github.com/lucideproxy/opendesk/host/internal/media/pipeline"
)

var errNotPaintable = errors.New("this picture cannot be painted on")

type canvasPool struct {
	drawing   bgra.Bitmap
	converter *nv12.Converter
	images    Images
}

func NewCanvasPool(size media.Size) (pipeline.CanvasPool[*Surface], error) {
	return &canvasPool{drawing: bgra.New(size), converter: nv12.NewConverter(size, size)}, nil
}

func (c *canvasPool) Take() (*Surface, error) {
	image := c.images.Take(c.drawing.Size)
	taken := InMemory(image, func() { c.images.Return(image) })
	taken.canvas = c
	return taken, nil
}

func (c *canvasPool) Release() {}

func (s *Surface) Paint(draw func(pixels []byte, stride int)) error {
	if s.canvas == nil {
		return errNotPaintable
	}
	draw(s.canvas.drawing.Pixels, s.canvas.drawing.Stride)
	s.canvas.converter.Convert(s.image, s.canvas.drawing)
	return nil
}
