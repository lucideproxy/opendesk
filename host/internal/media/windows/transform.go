//go:build windows

package windows

import (
	"errors"
	"log/slog"
	"math"
	"slices"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/encoding"
	"github.com/lucideproxy/opendesk/host/internal/media/nv12"
	"github.com/lucideproxy/opendesk/host/internal/media/pipeline"
	"github.com/lucideproxy/opendesk/host/internal/media/surface"
	"github.com/lucideproxy/opendesk/host/internal/media/windows/foundation"
	"github.com/lucideproxy/opendesk/host/internal/media/windows/graphics"
)

type encoderTransform struct {
	foundation.Transform
	activation foundation.Activation
	codec      foundation.Codec
	events     foundation.Events
	manager    foundation.DeviceManager
	device     *graphics.Device
	loans      []loan
	size       int
	alignment  int
	streaming  bool
}

type loan struct {
	picture *videoPicture
	sample  foundation.Sample
}

func (l loan) end() {
	l.sample.Release()
	l.picture.returned()
}

func (e *encoderTransform) prepare(vendor uint32, device *graphics.Device, settings pipeline.EncoderSettings) error {
	var err error
	if e.events, err = e.Unlock(); err != nil {
		return err
	}
	if err := e.FindStreams(); err != nil {
		return err
	}
	if e.codec, err = e.Codec(); err != nil {
		return err
	}
	configure(e.codec, vendor, settings)
	e.useDevice(device)
	if err := e.negotiate(formatOf(settings)); err != nil {
		return err
	}
	if e.size, e.alignment, err = e.InputLayout(nv12.Length(settings.Size)); err != nil {
		return err
	}
	e.streaming = true
	return e.BeginStreaming()
}

func (e *encoderTransform) session(settings pipeline.EncoderSettings) encoding.Session {
	var driven encoding.Transform = e
	if e.events.Object != nil {
		driven = encoding.Asynchronous(e, e.nextEvent)
	}
	opened := encoding.NewSession(driven, settings)
	if e.device == nil {
		return opened
	}
	return &deviceSession{Session: opened, device: e.device}
}

func formatOf(settings pipeline.EncoderSettings) foundation.VideoFormat {
	format := foundation.VideoFormat{
		Size: settings.Size, FPS: settings.FPS, Kbps: settings.Kbps, Profile: foundation.ProfileHigh,
	}
	if settings.Profile == media.ProfileBaseline {
		format.Profile = foundation.ProfileBaseline
	}
	return format
}

func (e *encoderTransform) useDevice(device *graphics.Device) {
	if device == nil || !e.WorksOnDevice() {
		return
	}
	manager, err := foundation.NewDeviceManager(device.Object)
	if err == nil {
		e.manager = manager
		err = e.UseDevice(manager)
	}
	if err != nil {
		err = errors.Join(err, e.forgetDevice())
		slog.Debug("the encoder reads pictures from memory", "error", err)
		return
	}
	e.device = device.Keep()
}

func (e *encoderTransform) negotiate(format foundation.VideoFormat) error {
	err := e.SetFormat(format)
	if err == nil || e.device == nil {
		return err
	}
	err = errors.Join(err, e.forgetDevice())
	slog.Debug("the encoder reads pictures from memory", "error", err)
	e.device.Close()
	e.device = nil
	return e.SetFormat(format)
}

func (e *encoderTransform) forgetDevice() error {
	if e.manager.Object == nil {
		return nil
	}
	err := e.ForgetDevice()
	e.manager.Release()
	e.manager = foundation.DeviceManager{}
	return err
}

func (e *encoderTransform) nextEvent() (encoding.Event, error) {
	kind, waiting, err := e.events.Next()
	switch {
	case err != nil:
		return encoding.NoEvent, err
	case !waiting:
		return encoding.NoEvent, nil
	case kind == foundation.EventNeedInput:
		return encoding.NeedsInput, nil
	case kind == foundation.EventHaveOutput:
		return encoding.HasOutput, nil
	}
	return encoding.OtherEvent, nil
}

func (e *encoderTransform) Ready() (input, output bool, err error) { return true, true, nil }

func (e *encoderTransform) Put(shown *surface.Surface, at, duration time.Duration) error {
	e.settle()
	held := e.readable(shown)
	content, err := e.bufferFor(shown, held)
	if err != nil {
		return err
	}
	defer content.Release()
	sample, err := foundation.NewSample(content)
	if err != nil {
		return err
	}
	defer sample.Release()
	if err := sample.Schedule(at, duration); err != nil {
		return err
	}
	if held != nil {
		e.lend(held, sample)
	}
	err = e.Transform.Put(sample)
	if errors.Is(err, foundation.ErrNotAccepting) {
		return encoding.ErrNotAccepting
	}
	return err
}

func (e *encoderTransform) readable(shown *surface.Surface) *videoPicture {
	held, onDevice := shown.Hardware().(*videoPicture)
	if !onDevice || e.device == nil {
		return nil
	}
	return held
}

func (e *encoderTransform) lend(picture *videoPicture, sample foundation.Sample) {
	picture.lent()
	e.loans = append(e.loans, loan{picture: picture, sample: sample.Keep()})
}

func (e *encoderTransform) settle() {
	const onlyThisLoan = 1
	e.loans = slices.DeleteFunc(e.loans, func(open loan) bool {
		if open.sample.Users() > onlyThisLoan {
			return false
		}
		open.end()
		return true
	})
}

func (e *encoderTransform) bufferFor(shown *surface.Surface, held *videoPicture) (foundation.Buffer, error) {
	if held != nil {
		return foundation.NewTextureBuffer(held.texture.Object)
	}
	image, err := shown.Image()
	if err != nil {
		return foundation.Buffer{}, err
	}
	content, err := foundation.NewBuffer(e.size, e.alignment)
	if err != nil {
		return foundation.Buffer{}, err
	}
	if err := content.Write(image.Data); err != nil {
		content.Release()
		return foundation.Buffer{}, err
	}
	return content, nil
}

func (e *encoderTransform) Take() (encoding.Encoded, error) {
	sample, err := e.Transform.Take()
	if errors.Is(err, foundation.ErrFormatChanged) {
		if err := e.AcceptOfferedFormat(); err != nil {
			return encoding.Encoded{}, err
		}
		return encoding.Encoded{}, encoding.ErrNothingYet
	}
	if errors.Is(err, foundation.ErrNeedsMoreInput) {
		return encoding.Encoded{}, encoding.ErrNeedsPicture
	}
	if err != nil {
		return encoding.Encoded{}, err
	}
	if sample.Object == nil {
		return encoding.Encoded{}, encoding.ErrNothingYet
	}
	defer sample.Release()
	e.settle()
	data, err := sample.Bytes()
	if err != nil {
		return encoding.Encoded{}, err
	}
	at, err := sample.Time()
	if err != nil {
		at = math.MaxInt64
	}
	return encoding.Encoded{Data: data, At: at}, nil
}

func (e *encoderTransform) Header() ([]byte, error) { return e.SequenceHeader() }

func (e *encoderTransform) ForceKeyframe() error {
	return e.codec.SetNumber(&foundation.SettingForceKeyframe, 1)
}

func (e *encoderTransform) SetBitrate(kbps int) error { return setBitrate(e.codec, kbps) }

func (e *encoderTransform) Close() {
	var failures error
	if e.streaming {
		failures = e.EndStreaming()
	}
	failures = errors.Join(failures, e.forgetDevice())
	e.codec.Release()
	e.events.Release()
	failures = errors.Join(failures, e.activation.Shutdown())
	e.Release()
	for _, open := range e.loans {
		open.end()
	}
	e.loans = nil
	if e.device != nil {
		e.device.Close()
	}
	if failures != nil {
		slog.Debug("the encoder did not stop cleanly", "error", failures)
	}
}
