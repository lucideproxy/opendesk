//go:build windows

package windows

import (
	"errors"
	"fmt"
	"log/slog"

	displaywindows "github.com/lucideproxy/opendesk/host/internal/display/windows"
	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/encoding"
	"github.com/lucideproxy/opendesk/host/internal/media/pipeline"
	"github.com/lucideproxy/opendesk/host/internal/media/windows/foundation"
	"github.com/lucideproxy/opendesk/host/internal/media/windows/graphics"
	"github.com/lucideproxy/opendesk/host/internal/win32"
)

const (
	vendorNvidia   = 0x10de
	vendorIntel    = 0x8086
	vendorQualcomm = 0x5143
	vendorNone     = 0
)

var errBaselineRefused = errors.New("this encoder is unreliable with the baseline profile")

type mediaFoundation struct{}

type codec struct {
	activation foundation.Activation
	name       string
	vendor     uint32
	device     *graphics.Device
}

func (mediaFoundation) EnterThread() (leave func(), err error) {
	leaveApartment, err := win32.EnterApartment()
	if err != nil {
		return nil, err
	}
	stop, err := foundation.Start()
	if err != nil {
		leaveApartment()
		return nil, err
	}
	relax := hurryThread()
	return func() {
		relax()
		stop()
		leaveApartment()
	}, nil
}

func (mediaFoundation) Codecs(of any) ([]encoding.Codec, error) {
	device, _ := of.(*graphics.Device)
	var found []encoding.Codec
	if adapter, err := adapterOf(device); err != nil {
		slog.Debug("looking only for software encoders", "error", err)
	} else {
		hardware, err := foundation.HardwareEncoders(adapter)
		if err != nil {
			slog.Warn("cannot look for hardware encoders", "error", err)
		}
		for _, activation := range hardware {
			found = append(found, newCodec(activation, "hardware", adapter.Vendor, device))
		}
	}
	software, err := foundation.SoftwareEncoders()
	if err != nil && len(found) == 0 {
		return nil, err
	}
	for _, activation := range software {
		found = append(found, newCodec(activation, "software", vendorNone, nil))
	}
	return found, nil
}

func adapterOf(device *graphics.Device) (foundation.Adapter, error) {
	if device != nil {
		return foundation.Adapter{Identifier: device.Adapter.Identifier, Vendor: device.Adapter.Vendor}, nil
	}
	shown, err := displaywindows.Primary()
	if err != nil {
		return foundation.Adapter{}, err
	}
	adapter, err := graphics.AdapterShowing(shown.Device)
	if err != nil {
		return foundation.Adapter{}, err
	}
	defer adapter.Release()
	return foundation.Adapter{Identifier: adapter.Identifier, Vendor: adapter.Vendor}, nil
}

func newCodec(activation foundation.Activation, kind string, vendor uint32, device *graphics.Device) *codec {
	if device != nil {
		device.Keep()
	}
	return &codec{
		activation: activation, name: fmt.Sprintf("%s (%s)", activation.Name(), kind), vendor: vendor, device: device,
	}
}

func (c *codec) Name() string { return c.name }

func (c *codec) Release() {
	c.activation.Release()
	if c.device != nil {
		c.device.Close()
	}
}

func (c *codec) Open(settings pipeline.EncoderSettings) (encoding.Session, error) {
	if c.vendor == vendorNvidia && settings.Profile == media.ProfileBaseline {
		return nil, errBaselineRefused
	}
	transform, err := c.activation.Activate()
	if err != nil {
		return nil, err
	}
	started := &encoderTransform{Transform: transform, activation: c.activation}
	if err := started.prepare(c.vendor, c.device, settings); err != nil {
		started.Close()
		return nil, err
	}
	if started.events.Object == nil {
		return encoding.NewSession(started, settings), nil
	}
	return encoding.NewSession(encoding.Asynchronous(started, started.nextEvent), settings), nil
}
