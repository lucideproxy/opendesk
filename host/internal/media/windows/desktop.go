//go:build windows

package windows

import (
	"errors"
	"fmt"
	"log/slog"
	"runtime"

	"golang.org/x/sys/windows"

	displaywindows "github.com/lucideproxy/opendesk/host/internal/display/windows"
	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/capture"
	"github.com/lucideproxy/opendesk/host/internal/media/windows/gdi"
	"github.com/lucideproxy/opendesk/host/internal/media/windows/graphics"
	"github.com/lucideproxy/opendesk/host/internal/win32"
)

const everyRight = windows.GENERIC_ALL

var (
	openInputDesktop = user.NewProc("OpenInputDesktop")
	getThreadDesktop = user.NewProc("GetThreadDesktop")
	setThreadDesktop = user.NewProc("SetThreadDesktop")
	closeDesktop     = user.NewProc("CloseDesktop")
)

type desktop struct {
	device   *graphics.Device
	original uintptr
	attached uintptr
}

func (d *desktop) Enter() (leave func(), err error) {
	runtime.LockOSThread()
	leaveApartment, err := win32.EnterApartment()
	if err != nil {
		return nil, err
	}
	d.original, _, _ = getThreadDesktop.Call(uintptr(windows.GetCurrentThreadId()))
	relax, release := hurryThread(), keepDisplayOn()
	return func() {
		d.forgetDevice()
		d.detach()
		release()
		relax()
		leaveApartment()
	}, nil
}

func (d *desktop) Display() (capture.Display, error) {
	shown, err := displaywindows.Primary()
	if err != nil {
		return capture.Display{}, err
	}
	size := media.Size{Width: shown.Width, Height: shown.Height}
	return capture.Display{Name: shown.Device, X: shown.X, Y: shown.Y, Size: size}, nil
}

func (d *desktop) Duplicate(shown capture.Display, hideCursor bool) (capture.Grabber, error) {
	if err := d.attach(); err != nil {
		return nil, err
	}
	if err := d.prepareDevice(shown.Name); err != nil {
		return nil, err
	}
	duplication, err := d.device.Duplicate(shown.Name)
	if err != nil {
		err = duplicationError(err)
		if !errors.Is(err, capture.ErrLocked) {
			d.forgetDevice()
		}
		return nil, err
	}
	return newDuplicator(d.device, duplication, shown.Size, hideCursor), nil
}

func (d *desktop) Copy(shown capture.Display, hideCursor bool) (capture.Grabber, error) {
	if err := d.attach(); err != nil {
		return nil, err
	}
	return capture.NewCopier(shown, hideCursor, newCanvas, d.attach)
}

func newCanvas(size media.Size) (capture.Canvas, error) { return gdi.NewCanvas(size) }

func (d *desktop) prepareDevice(display string) error {
	if d.device != nil && d.device.Lost() == nil {
		return nil
	}
	d.forgetDevice()
	adapter, err := graphics.AdapterShowing(display)
	if err != nil {
		return err
	}
	name := adapter.Name
	device, err := graphics.Open(adapter)
	if err != nil {
		return err
	}
	slog.Info("sharing the screen", "display", display, "adapter", name, "video processor", device.CanProcessVideo())
	d.device = device
	return nil
}

func (d *desktop) forgetDevice() {
	if d.device != nil {
		d.device.Close()
		d.device = nil
	}
}

func (d *desktop) attach() error {
	const noFlags, notInherited = 0, 0
	current, _, err := openInputDesktop.Call(noFlags, notInherited, everyRight)
	if current == 0 {
		return fmt.Errorf("%w: %w", capture.ErrLocked, err)
	}
	if done, _, err := setThreadDesktop.Call(current); done == 0 {
		_, _, _ = closeDesktop.Call(current)
		return fmt.Errorf("follow the active desktop: %w", err)
	}
	if d.attached != 0 {
		_, _, _ = closeDesktop.Call(d.attached)
	}
	d.attached = current
	return nil
}

func (d *desktop) detach() {
	if d.attached == 0 {
		return
	}
	_, _, _ = setThreadDesktop.Call(d.original)
	_, _, _ = closeDesktop.Call(d.attached)
	d.attached = 0
}
