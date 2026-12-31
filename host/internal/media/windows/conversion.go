//go:build windows

package windows

import (
	"errors"
	"log/slog"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/bgra"
	"github.com/lucideproxy/opendesk/host/internal/media/nv12"
	"github.com/lucideproxy/opendesk/host/internal/media/surface"
	"github.com/lucideproxy/opendesk/host/internal/media/windows/graphics"
)

type conversion interface {
	take(desktop *graphics.Texture, size media.Size) (*surface.Surface, error)
	close()
}

type bestConversion struct {
	conversion
	spare  *memoryConversion
	device *graphics.Device
	turns  int
	inside bool
}

func newConversion(device *graphics.Device, turns int) *bestConversion {
	if !device.CanProcessVideo() {
		return &bestConversion{conversion: newMemoryConversion(device, turns), device: device, turns: turns}
	}
	return &bestConversion{conversion: &deviceConversion{device: device, turns: turns}, device: device, turns: turns, inside: true}
}

func (b *bestConversion) take(desktop *graphics.Texture, size media.Size) (*surface.Surface, error) {
	taken, err := b.conversion.take(desktop, size)
	if err == nil || !b.inside || b.device.Lost() != nil {
		return taken, err
	}
	if errors.Is(err, errPicturesInUse) {
		if b.spare == nil {
			slog.Warn("converting single pictures in memory while encoders read all the others", "error", err)
		}
		return b.takeSpare(desktop, size)
	}
	slog.Warn("converting pictures without the graphics adapter", "error", err)
	b.close()
	b.conversion, b.inside = newMemoryConversion(b.device, b.turns), false
	return b.conversion.take(desktop, size)
}

func (b *bestConversion) takeSpare(desktop *graphics.Texture, size media.Size) (*surface.Surface, error) {
	if b.spare == nil {
		b.spare = newMemoryConversion(b.device, b.turns)
	}
	taken, err := b.spare.take(desktop, size)
	if err != nil {
		return nil, err
	}
	image, err := taken.Image()
	if err != nil {
		taken.Release()
		return nil, err
	}
	device := b.device.Keep()
	return surface.OnDevice(size, &memoryPicture{device: device, image: image}, func() {
		taken.Release()
		device.Close()
	}), nil
}

func (b *bestConversion) close() {
	b.conversion.close()
	if b.spare != nil {
		b.spare.close()
		b.spare = nil
	}
}

type deviceConversion struct {
	device  *graphics.Device
	turns   int
	desktop *graphics.Texture
	scaler  *graphics.Scaler
	pool    *picturePool
}

func (d *deviceConversion) take(desktop *graphics.Texture, size media.Size) (*surface.Surface, error) {
	if d.desktop != desktop || d.pool.size != size {
		if err := d.adapt(desktop, size); err != nil {
			return nil, err
		}
	}
	picture, err := d.pool.take(d.scaler)
	if err != nil {
		return nil, err
	}
	taken := picture.surface()
	if err := d.scaler.Convert(picture.view); err != nil {
		taken.Release()
		return nil, err
	}
	d.device.Submit()
	return taken, nil
}

func (d *deviceConversion) adapt(desktop *graphics.Texture, size media.Size) error {
	d.close()
	scaler, err := d.device.NewScaler(desktop, size, d.turns)
	if err != nil {
		return err
	}
	d.desktop, d.scaler, d.pool = desktop, scaler, newPicturePool(d.device, size)
	return nil
}

func (d *deviceConversion) close() {
	if d.desktop == nil {
		return
	}
	d.pool.close()
	d.scaler.Close()
	d.desktop, d.scaler, d.pool = nil, nil, nil
}

type memoryConversion struct {
	device    *graphics.Device
	turns     int
	reader    *graphics.Texture
	upright   bgra.Bitmap
	converter *nv12.Converter
	images    *surface.Images
}

func newMemoryConversion(device *graphics.Device, turns int) *memoryConversion {
	return &memoryConversion{device: device, turns: turns, images: &surface.Images{}}
}

func (m *memoryConversion) take(desktop *graphics.Texture, size media.Size) (*surface.Surface, error) {
	if m.reader == nil || m.reader.Size != desktop.Size {
		m.close()
		reader, err := m.device.NewDesktopReader(desktop.Size)
		if err != nil {
			return nil, err
		}
		m.reader, m.upright = reader, bgra.New(bgra.Turned(desktop.Size, m.turns))
	}
	if !m.converter.Fits(m.upright.Size, size) {
		m.converter = nv12.NewConverter(m.upright.Size, size)
	}
	image := m.images.Take(size)
	m.device.Copy(m.reader, desktop.Object)
	err := m.device.Read(m.reader, desktop.Size.Height, func(pixels []byte, stride int) {
		m.convert(image, bgra.Bitmap{Size: desktop.Size, Stride: stride, Pixels: pixels})
	})
	if err != nil {
		return nil, err
	}
	return surface.InMemory(image, func() { m.images.Return(image) }), nil
}

func (m *memoryConversion) convert(image *nv12.Image, desktop bgra.Bitmap) {
	if m.turns == 0 {
		m.converter.Convert(image, desktop)
		return
	}
	desktop.Turn(m.upright, m.turns)
	m.converter.Convert(image, m.upright)
}

func (m *memoryConversion) close() {
	if m.reader != nil {
		m.reader.Release()
		m.reader = nil
	}
}
