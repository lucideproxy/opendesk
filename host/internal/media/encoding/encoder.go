package encoding

import (
	"errors"
	"fmt"
	"log/slog"

	"github.com/lucideproxy/opendesk/host/internal/media/pipeline"
	"github.com/lucideproxy/opendesk/host/internal/media/surface"
)

const mostIgnoredKeyframes = 3

var errNoAnchor = errors.New("the first picture is not a keyframe")

type encoder struct {
	settings pipeline.EncoderSettings
	history  *History
	thread   *thread
	choice   *choice
	active   *activeSession
}

type activeSession struct {
	Session
	name             string
	device           any
	kbps             int
	proven           bool
	outdated         bool
	ignoredKeyframes int
}

func NewFactory(system System, history *History, ceiling *Ceiling) pipeline.EncoderFactory[*surface.Surface] {
	verified := false
	return func(settings pipeline.EncoderSettings) (pipeline.Encoder[*surface.Surface], error) {
		thread, err := startThread(system.EnterThread)
		if err != nil {
			return nil, err
		}
		created := &encoder{
			settings: settings,
			history:  history,
			thread:   thread,
			choice:   &choice{system: system, history: history, ceiling: ceiling, thread: thread},
		}
		if !verified {
			if _, err := created.choice.codecsFor(nil); err != nil {
				created.Close()
				return nil, err
			}
			verified = true
		}
		return created, nil
	}
}

func (e *encoder) Encode(shown *surface.Surface, forceKeyframe bool) (pipeline.AccessUnit, error) {
	unit, err := e.encode(shown, forceKeyframe)
	if err != nil && shown.Lost() {
		return pipeline.AccessUnit{}, fmt.Errorf("%w: %w", pipeline.ErrPictureLost, err)
	}
	return unit, err
}

func (e *encoder) encode(shown *surface.Surface, forceKeyframe bool) (pipeline.AccessUnit, error) {
	if err := e.prepare(shown.Device(), forceKeyframe); err != nil {
		return pipeline.AccessUnit{}, err
	}
	session := e.active.Session
	unit, err := on(e.thread, func() (pipeline.AccessUnit, error) { return session.Encode(shown) },
		func(pipeline.AccessUnit) {})
	if err == nil && !e.active.proven && !unit.Keyframe {
		err = errNoAnchor
	}
	if err != nil {
		return pipeline.AccessUnit{}, e.broke(shown, err)
	}
	e.active.proven = true
	e.watchKeyframes(unit, forceKeyframe)
	return unit, nil
}

func (e *encoder) prepare(device any, forceKeyframe bool) error {
	if e.active == nil || e.active.outdated || e.active.device != device {
		return e.replace(device)
	}
	if !forceKeyframe {
		return nil
	}
	err := e.thread.do(e.active.ForceKeyframe)
	if err == nil || errors.Is(err, errStuck) {
		return err
	}
	slog.Debug("starting a new stream for a keyframe", "encoder", e.active.name, "error", err)
	return e.replace(device)
}

func (e *encoder) replace(device any) error {
	e.closeActive()
	opened, err := e.choice.open(device, affordable(e.settings))
	if err != nil {
		return err
	}
	e.active = opened
	return nil
}

func (e *encoder) broke(shown *surface.Surface, err error) error {
	if shown.Lost() || errors.Is(err, surface.ErrUnreadable) {
		return err
	}
	strikes := 1
	if !e.active.proven || errors.Is(err, errStuck) {
		strikes = mostStrikes
	}
	e.history.strike(e.active.name, strikes)
	return fmt.Errorf("%s: %w", e.active.name, err)
}

func (e *encoder) watchKeyframes(unit pipeline.AccessUnit, wanted bool) {
	switch {
	case unit.Keyframe:
		e.active.ignoredKeyframes = 0
	case wanted && !unit.Dropped():
		e.active.ignoredKeyframes++
		e.active.outdated = e.active.outdated || e.active.ignoredKeyframes >= mostIgnoredKeyframes
	}
}

func (e *encoder) SetRate(kbps, fps int) error {
	retimed := fps != e.settings.FPS
	e.settings.Kbps, e.settings.FPS = kbps, fps
	if e.active == nil || e.active.outdated {
		return nil
	}
	wanted := affordable(e.settings).Kbps
	if retimed {
		e.active.outdated = true
		return nil
	}
	err := e.thread.do(func() error { return e.active.SetBitrate(wanted) })
	if errors.Is(err, errStuck) {
		return err
	}
	if err == nil {
		e.active.kbps = wanted
	} else if isFarFrom(e.active.kbps, wanted) {
		slog.Debug("starting a new stream for another bitrate", "encoder", e.active.name, "error", err)
		e.active.outdated = true
	}
	return nil
}

func (e *encoder) closeActive() {
	if e.active == nil {
		return
	}
	closing := e.active.Session
	e.active = nil
	if err := e.thread.do(func() error {
		closing.Close()
		return nil
	}); err != nil {
		slog.Warn("the video encoder did not stop", "error", err)
	}
}

func (e *encoder) Close() {
	closing := e.active
	e.active = nil
	e.thread.finish(func() {
		if closing != nil {
			closing.Close()
		}
		e.choice.release()
	})
}
