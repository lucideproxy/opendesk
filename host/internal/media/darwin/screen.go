//go:build darwin

package darwin

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	displaydarwin "github.com/lucideproxy/opendesk/host/internal/display/darwin"
	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/pipeline"
)

const (
	displayCheckInterval = 250 * time.Millisecond
	stablePeriod         = 2 * time.Second
)

var errDisplayUnsettled = fmt.Errorf("%w: the display keeps changing", media.ErrUnavailable)

type captureSystem struct {
	permitted  func() bool
	power      displayPower
	isChanging func() bool
	start      func(waiting mailbox, config media.Config, wanted pipeline.Demand) (displayCapture, error)
}

type screenFeed struct {
	system      captureSystem
	config      media.Config
	wanted      pipeline.Demand
	initialSize media.Size
	capture     displayCapture
	startedAt   time.Time
	recovery    pipeline.Recovery
	letSleep    func()
	waiting     mailbox
	demands     pipeline.Latest[pipeline.Demand]
	failures    chan error
	cancel      context.CancelFunc
	supervising sync.WaitGroup
}

func NewScreenSource(shared *displaydarwin.Shared) media.Source {
	return newScreenSource(captureSystem{
		permitted:  screenCapturePermitted,
		power:      &systemPower{shared: shared},
		isChanging: shared.IsChanging,
		start: func(waiting mailbox, config media.Config, wanted pipeline.Demand) (displayCapture, error) {
			return startScreenCapture(shared, waiting, config, wanted)
		},
	}, newEncoder)
}

func newScreenSource(system captureSystem, newEncoder encoderFactory) media.Source {
	return pipeline.NewSource(func(
		ctx context.Context, config media.Config, wanted pipeline.Demand,
	) (pipeline.Feed[*surface], error) {
		return openScreen(ctx, system, config, wanted)
	}, newEncoder)
}

func openScreen(
	ctx context.Context, system captureSystem, config media.Config, wanted pipeline.Demand,
) (pipeline.Feed[*surface], error) {
	opened := &screenFeed{
		system:   system,
		config:   config,
		wanted:   wanted,
		waiting:  pipeline.NewMailbox[*surface](),
		demands:  pipeline.NewLatest[pipeline.Demand](),
		failures: make(chan error, 1),
	}
	if err := opened.startFirstCapture(ctx); err != nil {
		opened.allowSleep()
		return nil, err
	}
	opened.initialSize = opened.capture.size()
	ctx, opened.cancel = context.WithCancel(ctx)
	opened.supervising.Go(func() { opened.supervise(ctx) })
	return opened, nil
}

func (s *screenFeed) startFirstCapture(ctx context.Context) error {
	deadline := time.Now().Add(displayWakeTimeout)
	for {
		err := s.startCapture(ctx)
		if !errors.Is(err, errNoDisplay) || isPermanent(err) || time.Now().After(deadline) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(displayCheckInterval):
		}
	}
}

func (s *screenFeed) startCapture(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !s.system.permitted() {
		return media.ErrPermission
	}
	if err := wakeDisplay(ctx, s.system.power); err != nil {
		return err
	}
	s.preventSleep()
	capture, err := pipeline.Await(ctx, func() (displayCapture, error) {
		return s.system.start(s.waiting, s.config, s.wanted)
	}, s.abandonStart)
	if err != nil {
		return err
	}
	s.capture = capture
	s.startedAt = time.Now()
	return nil
}

func (s *screenFeed) abandonStart(abandoned displayCapture, err error) {
	if err != nil {
		s.config.ReportLateStop(err)
		return
	}
	abandoned.detach()
	s.waiting.Discard()
	s.config.ReportLateStop(media.UserStop(abandoned.stopped()))
	abandoned.finish()
}

func (s *screenFeed) supervise(ctx context.Context) {
	defer s.allowSleep()
	err := s.keepCapturing(ctx)
	if stopped := s.stopCapture(ctx); stopped != nil {
		err = stopped
	}
	if err != nil {
		s.failures <- err
	}
}

func (s *screenFeed) keepCapturing(ctx context.Context) error {
	checks := time.NewTicker(displayCheckInterval)
	defer checks.Stop()
	for {
		var err error
		select {
		case <-ctx.Done():
			return nil
		case s.wanted = <-s.demands:
			err = s.reconfigure(ctx)
		case cause := <-s.stopped():
			err = s.captureStopped(ctx, cause)
		case <-checks.C:
			err = s.checkCapture(ctx)
		}
		if err != nil {
			return err
		}
	}
}

func (s *screenFeed) stopped() <-chan error {
	if s.capture == nil {
		return nil
	}
	return s.capture.stopped()
}

func (s *screenFeed) captureStopped(ctx context.Context, cause error) error {
	slog.Warn("screen capture stopped", "error", cause)
	wasReplaced := s.system.isChanging() || s.capture.change() == displayReplaced
	if stopped := s.stopCapture(ctx); stopped != nil {
		return stopped
	}
	if wasReplaced && !errors.Is(cause, media.ErrStoppedByUser) {
		s.recovery.Succeeded()
		return nil
	}
	return s.giveUpOn(cause)
}

func (s *screenFeed) checkCapture(ctx context.Context) error {
	change := displaySteady
	if s.capture != nil {
		change = s.capture.change()
	}
	if s.system.isChanging() {
		return nil
	}
	if s.capture != nil {
		if change == displaySteady && !s.system.power.asleep() {
			if time.Since(s.startedAt) >= stablePeriod {
				s.recovery.Succeeded()
			}
			return nil
		}
		if stopped := s.stopCapture(ctx); stopped != nil {
			return stopped
		}
		if change == displayReplaced {
			s.recovery.Succeeded()
		} else if s.recovery.Exhausted() {
			return errDisplayUnsettled
		}
	}
	if err := s.startCapture(ctx); err != nil {
		slog.Warn("screen capture did not restart", "error", err)
		return s.giveUpOn(err)
	}
	return nil
}

func (s *screenFeed) giveUpOn(err error) error {
	if isPermanent(err) {
		return err
	}
	if s.recovery.Exhausted() {
		return fmt.Errorf("screen capture did not recover: %w", err)
	}
	return nil
}

func isPermanent(err error) bool {
	return errors.Is(err, media.ErrPermission) || errors.Is(err, media.ErrStoppedByUser)
}

func (s *screenFeed) reconfigure(ctx context.Context) error {
	if s.capture == nil {
		return nil
	}
	err := s.capture.reconfigure(ctx, s.wanted, s.config.ReportLateStop)
	if errors.Is(err, media.ErrStoppedByUser) {
		return err
	}
	if err != nil {
		slog.Warn("keeping the previous capture settings", "error", err)
	}
	return nil
}

func (s *screenFeed) stopCapture(ctx context.Context) (stoppedByUser error) {
	if s.capture == nil {
		return nil
	}
	stopping := s.capture
	s.capture = nil
	stopping.detach()
	stoppedByUser = media.UserStop(stopping.stopped())
	if err := pipeline.AwaitDone(ctx, func() error {
		stopping.finish()
		return nil
	}, func(error) {}); err != nil {
		slog.Debug("not waiting for screen capture to confirm that it stopped", "error", err)
	}
	return stoppedByUser
}

func (s *screenFeed) preventSleep() {
	if s.letSleep != nil {
		return
	}
	release, err := s.system.power.keepAwake()
	if err != nil {
		slog.Warn("the display may fall asleep while it is shared", "error", err)
		return
	}
	s.letSleep = release
}

func (s *screenFeed) allowSleep() {
	if s.letSleep != nil {
		s.letSleep()
		s.letSleep = nil
	}
}

func (s *screenFeed) Size() media.Size { return s.initialSize }

func (s *screenFeed) Pictures() <-chan picture { return s.waiting }

func (s *screenFeed) Failed() <-chan error { return s.failures }

func (s *screenFeed) Adjust(wanted pipeline.Demand) { s.demands.Set(wanted) }

func (s *screenFeed) Close() {
	s.cancel()
	s.supervising.Wait()
	s.waiting.Discard()
}
