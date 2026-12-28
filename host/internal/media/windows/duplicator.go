//go:build windows

package windows

import (
	"errors"
	"fmt"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/bgra"
	"github.com/lucideproxy/opendesk/host/internal/media/capture"
	"github.com/lucideproxy/opendesk/host/internal/media/surface"
	"github.com/lucideproxy/opendesk/host/internal/media/windows/graphics"
)

const (
	firstPictureDelay = 500 * time.Millisecond
	pointerPause      = 2 * time.Millisecond
)

type duplicator struct {
	device      *graphics.Device
	duplication *graphics.Duplication
	conversion  *bestConversion
	clock       counter
	size        media.Size
	desktop     *graphics.Texture
	pointer     *pointer
	openedAt    time.Time
	announced   bool
	holding     bool
}

func newDuplicator(
	device *graphics.Device, duplication *graphics.Duplication, size media.Size, hideCursor bool,
) *duplicator {
	made := &duplicator{
		device:      device.Keep(),
		duplication: duplication,
		conversion:  newConversion(device, duplication.QuarterTurns),
		clock:       newCounter(),
		size:        size,
		openedAt:    time.Now(),
	}
	if !hideCursor {
		made.pointer = &pointer{}
	}
	return made
}

func (d *duplicator) Size() media.Size { return d.size }

func (d *duplicator) Next(wait time.Duration) (shownAt time.Time, changed bool, err error) {
	d.releaseFrame()
	frame, err := d.duplication.Acquire(wait)
	if errors.Is(err, graphics.ErrTimeout) {
		shownAt, changed = d.announceStillScreen()
		return shownAt, changed, nil
	}
	if err != nil {
		return time.Time{}, false, duplicationError(err)
	}
	d.holding = true
	defer frame.Desktop.Release()
	presented := frame.Info.PresentedAt != 0
	if presented || d.desktop == nil {
		if err := d.keep(frame); err != nil {
			return time.Time{}, false, duplicationError(err)
		}
	}
	pointed := d.pointer != nil && d.pointer.follow(frame.Info, d.duplication)
	switch {
	case presented:
		d.announced = true
		return d.clock.timeOf(frame.Info.PresentedAt), true, nil
	case pointed && d.announced:
		return d.clock.timeOf(frame.Info.PointerChangedAt), true, nil
	}
	time.Sleep(pointerPause)
	shownAt, changed = d.announceStillScreen()
	return shownAt, changed, nil
}

func (d *duplicator) announceStillScreen() (shownAt time.Time, changed bool) {
	if d.announced || d.desktop == nil || time.Since(d.openedAt) < firstPictureDelay {
		return time.Time{}, false
	}
	d.announced = true
	return time.Now(), true
}

func (d *duplicator) keep(frame graphics.Frame) error {
	if d.desktop == nil || d.desktop.Size != frame.Size {
		d.forgetDesktop()
		desktop, err := d.device.NewDesktop(frame.Size)
		if err != nil {
			return err
		}
		d.desktop, d.size = desktop, bgra.Turned(frame.Size, d.duplication.QuarterTurns)
	}
	d.device.Copy(d.desktop, frame.Desktop)
	return nil
}

func (d *duplicator) Picture(size media.Size) (*surface.Surface, error) {
	if d.pointer != nil {
		erase, err := d.pointer.draw(d.device, d.desktop, d.duplication.QuarterTurns)
		if err != nil {
			return nil, duplicationError(err)
		}
		defer erase()
	}
	taken, err := d.conversion.take(d.desktop, size)
	return taken, duplicationError(err)
}

func (d *duplicator) releaseFrame() {
	if d.holding {
		d.holding = false
		_ = d.duplication.ReleaseFrame()
	}
}

func (d *duplicator) forgetDesktop() {
	if d.desktop != nil {
		d.desktop.Release()
		d.desktop = nil
	}
}

func (d *duplicator) Close() {
	d.releaseFrame()
	d.duplication.Release()
	d.conversion.close()
	if d.pointer != nil {
		d.pointer.close()
	}
	d.forgetDesktop()
	d.device.Close()
}

func duplicationError(err error) error {
	switch {
	case errors.Is(err, graphics.ErrAccessDenied), errors.Is(err, graphics.ErrSessionDisconnected):
		return fmt.Errorf("%w: %w", capture.ErrLocked, err)
	case errors.Is(err, graphics.ErrAccessLost):
		return fmt.Errorf("%w: %w", capture.ErrChanged, err)
	}
	return err
}
