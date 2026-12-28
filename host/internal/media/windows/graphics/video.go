//go:build windows

package graphics

import "github.com/lucideproxy/opendesk/host/internal/win32"

type video struct {
	device  *win32.Object
	context *win32.Object
	colors  *win32.Object
}

func openVideo(on *Device) *video {
	device, err := on.As(&interfaceVideoDevice)
	if err != nil {
		return nil
	}
	context, err := on.context.As(&interfaceVideoContext)
	if err != nil {
		device.Release()
		return nil
	}
	colors, err := on.context.As(&interfaceVideoContext1)
	if err != nil {
		colors = nil
	}
	return &video{device: device, context: context, colors: colors}
}

func (v *video) close() {
	if v == nil {
		return
	}
	v.colors.Release()
	v.context.Release()
	v.device.Release()
}
