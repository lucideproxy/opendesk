//go:build windows

package windows

import (
	"github.com/lucideproxy/opendesk/host/internal/media/encoding"
	"github.com/lucideproxy/opendesk/host/internal/media/pipeline"
	"github.com/lucideproxy/opendesk/host/internal/media/surface"
	"github.com/lucideproxy/opendesk/host/internal/media/windows/graphics"
)

type deviceSession struct {
	encoding.Session
	device *graphics.Device
}

func (d *deviceSession) Encode(shown *surface.Surface) (pipeline.AccessUnit, error) {
	defer d.device.Encoder.Claim()()
	return d.Session.Encode(shown)
}

func (d *deviceSession) ForceKeyframe() error {
	defer d.device.Encoder.Claim()()
	return d.Session.ForceKeyframe()
}

func (d *deviceSession) SetBitrate(kbps int) error {
	defer d.device.Encoder.Claim()()
	return d.Session.SetBitrate(kbps)
}

func (d *deviceSession) Close() {
	defer d.device.Encoder.Claim()()
	d.Session.Close()
}
