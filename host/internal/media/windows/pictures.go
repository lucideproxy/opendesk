//go:build windows

package windows

import (
	"errors"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/nv12"
	"github.com/lucideproxy/opendesk/host/internal/media/surface"
	"github.com/lucideproxy/opendesk/host/internal/media/windows/graphics"
	"github.com/lucideproxy/opendesk/host/internal/win32"
)

const (
	mostPictures = 8
	mostReplaced = mostPictures
)

var errPicturesInUse = errors.New("every video picture is still in use")

type videoPicture struct {
	pool     *picturePool
	texture  *graphics.Texture
	view     *win32.Object
	users    int
	loans    atomic.Int32
	orphaned bool
	image    *nv12.Image
}

type memoryPicture struct {
	device *graphics.Device
	image  *nv12.Image
}

type picturePool struct {
	device   *graphics.Device
	size     media.Size
	lock     sync.Mutex
	made     []*videoPicture
	idle     []*videoPicture
	replaced []*videoPicture
	reader   *graphics.Texture
	taken    int
	closed   bool
}

func newPicturePool(device *graphics.Device, size media.Size) *picturePool {
	return &picturePool{device: device.Keep(), size: size}
}

func (p *picturePool) take(scaler *graphics.Scaler) (*videoPicture, error) {
	p.lock.Lock()
	defer p.lock.Unlock()
	next := slices.IndexFunc(p.idle, (*videoPicture).forgotten)
	if next < 0 && len(p.made) < mostPictures {
		picture, err := p.create(scaler)
		if err != nil {
			return nil, err
		}
		p.made, p.idle = append(p.made, picture), append(p.idle, picture)
		next = len(p.idle) - 1
	}
	if next < 0 {
		next = slices.IndexFunc(p.idle, (*videoPicture).unread)
	}
	if next < 0 {
		replaced, err := p.replaceOrphan(scaler)
		if err != nil {
			return nil, err
		}
		next = replaced
	}
	taken := p.idle[next]
	taken.orphaned = false
	p.idle = slices.Delete(p.idle, next, next+1)
	p.taken++
	return taken, nil
}

func (p *picturePool) replaceOrphan(scaler *graphics.Scaler) (int, error) {
	p.replaced = slices.DeleteFunc(p.replaced, (*videoPicture).unread)
	orphan := slices.IndexFunc(p.idle, func(picture *videoPicture) bool { return picture.orphaned })
	if orphan < 0 || len(p.replaced) >= mostReplaced {
		return 0, errPicturesInUse
	}
	fresh, err := p.create(scaler)
	if err != nil {
		return 0, fmt.Errorf("%w: %w", errPicturesInUse, err)
	}
	old := p.idle[orphan]
	p.idle[orphan], p.made[slices.Index(p.made, old)] = fresh, fresh
	p.replaced = append(p.replaced, old)
	old.release()
	return orphan, nil
}

func (p *picturePool) create(scaler *graphics.Scaler) (*videoPicture, error) {
	texture, err := p.device.NewPicture(p.size)
	if err != nil {
		return nil, err
	}
	view, err := scaler.View(texture)
	if err != nil {
		texture.Release()
		return nil, err
	}
	return &videoPicture{pool: p, texture: texture, view: view, users: texture.Users()}, nil
}

func (p *picturePool) giveBack(picture *videoPicture) {
	p.lock.Lock()
	defer p.lock.Unlock()
	p.taken--
	p.idle = append(p.idle, picture)
	p.releaseWhenUnused()
}

func (p *picturePool) close() {
	p.lock.Lock()
	defer p.lock.Unlock()
	p.closed = true
	p.releaseWhenUnused()
}

func (p *picturePool) releaseWhenUnused() {
	if !p.closed || p.taken > 0 {
		return
	}
	for _, picture := range p.made {
		picture.release()
	}
	if p.reader != nil {
		p.reader.Release()
	}
	p.made, p.idle, p.replaced, p.reader = nil, nil, nil, nil
	p.device.Close()
}

func (v *videoPicture) surface() *surface.Surface {
	return surface.OnDevice(v.pool.size, v, func() { v.pool.giveBack(v) })
}

func (v *videoPicture) release() {
	v.view.Release()
	v.texture.Release()
}

func (v *videoPicture) lent() { v.loans.Add(1) }

func (v *videoPicture) returned() { v.loans.Add(-1) }

func (v *videoPicture) orphan() {
	v.pool.lock.Lock()
	defer v.pool.lock.Unlock()
	v.orphaned = true
}

func (v *videoPicture) unread() bool { return v.loans.Load() == 0 }

func (v *videoPicture) forgotten() bool { return v.unread() && v.texture.Users() <= v.users }

func (v *videoPicture) Device() any { return v.pool.device }

func (v *videoPicture) Lost() bool { return v.pool.device.Lost() != nil }

func (v *videoPicture) Read() (*nv12.Image, error) {
	v.pool.lock.Lock()
	defer v.pool.lock.Unlock()
	device, size := v.pool.device, v.pool.size
	defer device.Encoder.Claim()()
	if v.pool.reader == nil {
		reader, err := device.NewPictureReader(size)
		if err != nil {
			return nil, err
		}
		v.pool.reader = reader
	}
	if v.image == nil {
		v.image = nv12.NewImage(size)
	}
	device.Copy(v.pool.reader, v.texture.Object)
	err := device.Read(v.pool.reader, nv12.Rows(size), v.image.CopyFrom)
	if err != nil {
		return nil, err
	}
	return v.image, nil
}

func (m *memoryPicture) Device() any { return m.device }

func (m *memoryPicture) Lost() bool { return m.device.Lost() != nil }

func (m *memoryPicture) Read() (*nv12.Image, error) { return m.image, nil }
