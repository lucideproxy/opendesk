package encoding

import (
	"errors"
	"fmt"
	"log/slog"

	"github.com/lucideproxy/opendesk/host/internal/media/pipeline"
)

type choice struct {
	system  System
	history *History
	ceiling *Ceiling
	thread  *thread
	codecs  []Codec
	device  any
}

func (c *choice) open(device any, settings pipeline.EncoderSettings) (*activeSession, error) {
	codecs, err := c.codecsFor(device)
	if err != nil {
		return nil, err
	}
	var failure error
	for _, candidate := range codecs {
		if !c.history.trusts(candidate.Name()) {
			continue
		}
		opened, err := on(c.thread, func() (Session, error) { return candidate.Open(settings) }, Session.Close)
		if errors.Is(err, errStuck) {
			c.history.strike(candidate.Name(), mostStrikes)
			return nil, fmt.Errorf("%s: %w", candidate.Name(), err)
		}
		if err != nil {
			slog.Warn("a video encoder did not start", "encoder", candidate.Name(), "error", err)
			failure = err
			continue
		}
		slog.Info("encoding video", "encoder", candidate.Name(), "width", settings.Size.Width,
			"height", settings.Size.Height, "fps", settings.FPS, "kbps", settings.Kbps)
		return &activeSession{Session: opened, name: candidate.Name(), device: device, kbps: settings.Kbps}, nil
	}
	if failure == nil {
		c.history.forget()
		return nil, ErrNoEncoder
	}
	c.ceiling.refused(settings.Size)
	return nil, fmt.Errorf("%w: %w", ErrNoEncoder, failure)
}

func (c *choice) codecsFor(device any) ([]Codec, error) {
	if c.codecs != nil && c.device == device {
		return c.codecs, nil
	}
	found, err := on(c.thread, func() ([]Codec, error) {
		c.release()
		return c.system.Codecs(device)
	}, releaseAll)
	if err != nil {
		return nil, err
	}
	if len(found) == 0 {
		return nil, ErrNoEncoder
	}
	c.codecs, c.device = found, device
	return found, nil
}

func (c *choice) release() {
	releaseAll(c.codecs)
	c.codecs = nil
}

func releaseAll(codecs []Codec) {
	for _, codec := range codecs {
		codec.Release()
	}
}
