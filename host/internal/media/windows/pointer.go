//go:build windows

package windows

import (
	"log/slog"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/bgra"
	"github.com/lucideproxy/opendesk/host/internal/media/windows/graphics"
)

type pointer struct {
	shape   *bgra.Pointer
	x, y    int
	visible bool
	reader  *graphics.Texture
}

func (p *pointer) follow(info graphics.FrameInfo, from *graphics.Duplication) (changed bool) {
	if info.PointerShapeSize != 0 {
		p.learnShape(info.PointerShapeSize, from)
		changed = p.visible
	}
	if info.PointerChangedAt == 0 {
		return changed
	}
	x, y, visible := int(info.PointerX), int(info.PointerY), info.PointerVisible != 0
	moved := visible && (x != p.x || y != p.y)
	changed = changed || moved || visible != p.visible
	p.x, p.y, p.visible = x, y, visible
	return changed
}

func (p *pointer) learnShape(size uint32, from *graphics.Duplication) {
	described, pixels, err := from.PointerShape(size)
	if err != nil {
		slog.Debug("keeping the previous pointer", "error", err)
		return
	}
	shape, err := bgra.NewPointer(bgra.PointerLayout{
		Kind:   int(described.Kind),
		Width:  int(described.Width),
		Height: int(described.Height),
		Stride: int(described.Stride),
	}, pixels)
	if err != nil {
		slog.Debug("keeping the previous pointer", "error", err)
		return
	}
	p.shape = shape
}

func (p *pointer) draw(device *graphics.Device, desktop *graphics.Texture, turns int) (erase func(), err error) {
	if p.shape == nil || !p.visible {
		return func() {}, nil
	}
	upright := bgra.Turned(desktop.Size, turns)
	covered := p.shape.At(p.x, p.y).Within(upright)
	if covered.Empty() {
		return func() {}, nil
	}
	area := covered.Turned(upright, -turns)
	below, err := p.read(device, desktop, area)
	if err != nil {
		return nil, err
	}
	shown := bgra.New(covered.Size)
	below.Turn(shown, turns)
	p.shape.Draw(shown, p.x-covered.X, p.y-covered.Y)
	blended := bgra.New(area.Size)
	shown.Turn(blended, -turns)
	device.WriteArea(desktop, area, blended)
	return func() { device.WriteArea(desktop, area, below) }, nil
}

func (p *pointer) read(device *graphics.Device, desktop *graphics.Texture, area bgra.Area) (bgra.Bitmap, error) {
	if p.reader == nil || p.reader.Size.Width < area.Size.Width || p.reader.Size.Height < area.Size.Height {
		p.close()
		side := max(area.Size.Width, area.Size.Height)
		reader, err := device.NewDesktopReader(media.Size{Width: side, Height: side})
		if err != nil {
			return bgra.Bitmap{}, err
		}
		p.reader = reader
	}
	device.CopyArea(p.reader, desktop, area)
	below := bgra.New(area.Size)
	err := device.Read(p.reader, area.Size.Height, func(pixels []byte, stride int) {
		bgra.Bitmap{Size: area.Size, Stride: stride, Pixels: pixels}.CopyTo(below)
	})
	return below, err
}

func (p *pointer) close() {
	if p.reader != nil {
		p.reader.Release()
		p.reader = nil
	}
}
