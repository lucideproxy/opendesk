package linux

import (
	"context"
	"errors"
	"fmt"

	"github.com/jezek/xgb/xfixes"

	"github.com/lucideproxy/opendesk/host/internal/cursor"
	"github.com/lucideproxy/opendesk/host/internal/cursor/shapes"
	"github.com/lucideproxy/opendesk/host/internal/x11"
)

type Watcher struct{}

func (Watcher) Watch(ctx context.Context, changed func(cursor.State)) error {
	if ctx.Err() != nil {
		return nil
	}
	display, err := x11.Open()
	if err != nil {
		return fmt.Errorf("%w: %w", cursor.ErrUnavailable, err)
	}
	defer display.Close()
	if err := xfixes.Init(display.Conn); err != nil {
		return fmt.Errorf("%w: %w", cursor.ErrUnavailable, err)
	}
	if _, err := xfixes.QueryVersion(display.Conn, 2, 0).Reply(); err != nil {
		return fmt.Errorf("%w: negotiate XFIXES: %w", cursor.ErrUnavailable, err)
	}
	reader := &pointer{display: display}
	return shapes.Watch(ctx, shapes.Source{
		Display: reader.area, Location: reader.location, Visible: reader.visible, Look: reader.look, Scale: shapes.Shrink,
	}, changed)
}

type pointer struct {
	display *x11.Display
	image   *xfixes.GetCursorImageReply
}

func (p *pointer) area() (shapes.Area, error) {
	size, err := p.display.Size()
	return shapes.Area{Width: float64(size.Width), Height: float64(size.Height), PointWidth: float64(size.Width)}, err
}

func (p *pointer) location() (shapes.Point, error) {
	image, err := xfixes.GetCursorImage(p.display.Conn).Reply()
	if err != nil {
		return shapes.Point{}, fmt.Errorf("read the X11 pointer: %w", err)
	}
	if max(image.Width, image.Height) > shapes.MaxPixelSide || len(image.CursorImage) != int(image.Width)*int(image.Height) {
		return shapes.Point{}, errors.New("invalid X11 pointer size")
	}
	p.image = image
	return shapes.Point{X: float64(image.X), Y: float64(image.Y)}, nil
}

func (p *pointer) visible() bool {
	for _, pixel := range p.image.CursorImage {
		if pixel>>24 != 0 {
			return true
		}
	}
	return false
}

func (p *pointer) look(into *shapes.Look) error {
	image := p.image
	into.Width, into.Height = float64(image.Width), float64(image.Height)
	into.Hotspot = shapes.Point{X: float64(image.Xhot), Y: float64(image.Yhot)}
	into.Pixels.Resize(int(image.Width), int(image.Height))
	for index, argb := range image.CursorImage {
		rgba := into.Pixels.Data[index*4:]
		rgba[0], rgba[1], rgba[2], rgba[3] = byte(argb>>16), byte(argb>>8), byte(argb), byte(argb>>24)
	}
	return nil
}
