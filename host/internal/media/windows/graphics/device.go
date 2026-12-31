//go:build windows

package graphics

import (
	"errors"
	"fmt"
	"sync/atomic"
	"unsafe"

	"github.com/lucideproxy/opendesk/host/internal/media/performance"
	"github.com/lucideproxy/opendesk/host/internal/win32"
)

const (
	methodRemovedReason  = 39
	methodProtectSharing = 5

	driverFromAdapter = 0
	supportsBGRA      = 0x20
	supportsVideo     = 0x800
	sdkVersion        = 7
)

type Device struct {
	*win32.Object
	Adapter *Adapter
	Encoder performance.Precedence
	context *win32.Object
	video   *video
	users   atomic.Int32
}

func Open(adapter *Adapter) (*Device, error) {
	opened, err := open(adapter, supportsBGRA|supportsVideo)
	if err != nil {
		opened, err = open(adapter, supportsBGRA)
	}
	if err != nil {
		adapter.Release()
		return nil, fmt.Errorf("start %s: %w", adapter.Name, err)
	}
	opened.Adapter = adapter
	opened.users.Store(1)
	if err := opened.allowSharing(); err != nil {
		opened.Close()
		return nil, err
	}
	opened.video = openVideo(opened)
	return opened, nil
}

func open(adapter *Adapter, flags uintptr) (*Device, error) {
	if err := createDevice.Find(); err != nil {
		return nil, err
	}
	const anyLevel, noModule = 0, 0
	opened := &Device{}
	result, _, _ := createDevice.Call(uintptr(unsafe.Pointer(adapter.Object)), driverFromAdapter, noModule, flags,
		anyLevel, anyLevel, sdkVersion, uintptr(unsafe.Pointer(&opened.Object)), 0,
		uintptr(unsafe.Pointer(&opened.context)))
	return opened, win32.Check(result)
}

func (d *Device) allowSharing() error {
	sharing, err := d.As(&interfaceSharing)
	if err != nil {
		return fmt.Errorf("share the graphics device between threads: %w", err)
	}
	sharing.Value(methodProtectSharing, 1)
	sharing.Release()
	return nil
}

func (d *Device) Keep() *Device {
	d.users.Add(1)
	return d
}

func (d *Device) Close() {
	if d.users.Add(-1) > 0 {
		return
	}
	d.video.close()
	d.context.Release()
	d.Release()
	d.Adapter.Release()
}

func (d *Device) Lost() error { return d.Call(methodRemovedReason) }

func (d *Device) CanProcessVideo() bool { return d.video != nil }

func IsLost(err error) bool {
	return errors.Is(err, ErrDeviceRemoved) || errors.Is(err, ErrDeviceReset) || errors.Is(err, ErrDeviceHung)
}
