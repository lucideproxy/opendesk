package capture

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/pipeline"
	"github.com/lucideproxy/opendesk/host/internal/media/surface"
)

const (
	longestWait = 100 * time.Millisecond
	longestStop = 5 * time.Second
)

type picture = pipeline.Picture[*surface.Surface]

type feed struct {
	system      System
	largestArea func() int
	screen      screen
	wanted      pipeline.Demand
	limiter     limiter
	recovery    pipeline.Recovery
	delivered   media.Size
	begun       bool
	seen        bool
	steady      bool

	size      media.Size
	started   chan media.Size
	waiting   pipeline.Mailbox[*surface.Surface]
	demands   pipeline.Latest[pipeline.Demand]
	failures  chan error
	capturing *pipeline.Task
}

func Open(system System, largestArea func() int) pipeline.FeedOpener[*surface.Surface] {
	return func(
		ctx context.Context, config media.Config, wanted pipeline.Demand,
	) (pipeline.Feed[*surface.Surface], error) {
		opened := &feed{
			system:      system,
			largestArea: largestArea,
			screen:      screen{system: system, hideCursor: config.HideCursor},
			wanted:      wanted,
			started:     make(chan media.Size, 1),
			waiting:     pipeline.NewMailbox[*surface.Surface](),
			demands:     pipeline.NewLatest[pipeline.Demand](),
			failures:    make(chan error, 1),
		}
		opened.capturing = pipeline.Launch(ctx, opened.capture)
		var err error
		select {
		case opened.size = <-opened.started:
			return opened, nil
		case err = <-opened.failures:
		case <-ctx.Done():
			err = ctx.Err()
		}
		opened.Close()
		return nil, err
	}
}

func (f *feed) capture(ctx context.Context) {
	leave, err := f.system.Enter()
	if err != nil {
		f.failures <- fmt.Errorf("%w: %w", media.ErrUnavailable, err)
		return
	}
	defer leave()
	defer f.screen.close()
	for ctx.Err() == nil {
		err := f.advance(ctx)
		if err == nil {
			continue
		}
		slog.Debug("the screen cannot be shared right now", "error", err)
		if errors.Is(err, ErrLocked) {
			f.recovery.Succeeded()
			f.hold()
		} else if f.recovery.Exhausted() {
			f.failures <- fmt.Errorf("%w: %w", media.ErrUnavailable, err)
			return
		}
		if !f.steady {
			f.pause(ctx, pipeline.RetryDelay)
		}
		f.steady = false
	}
}

func (f *feed) advance(ctx context.Context) error {
	if err := f.screen.prepare(); err != nil {
		return err
	}
	f.begin()
	f.pause(ctx, time.Until(f.limiter.due))
	if ctx.Err() != nil {
		return nil
	}
	shown, changed, err := f.screen.next(f.limiter.patience())
	if err != nil {
		f.limiter.forget()
		return err
	}
	size := f.targetSize()
	fps := pipeline.AllowedFrameRate(size, f.wanted.FPS)
	switch {
	case changed && !f.limiter.allows(shown, fps):
		f.limiter.withhold(shown)
		return nil
	case !changed && f.limiter.overdue():
		shown = Update{At: f.limiter.withheld}
	case !changed && (!f.screen.ready || size == f.delivered):
		return nil
	case !changed:
		shown = Update{At: time.Now()}
	}
	taken, err := f.screen.picture(size)
	if err != nil {
		f.limiter.forget()
		return err
	}
	f.deliver(taken, shown.At)
	f.limiter.taken(shown, fps)
	f.recovery.Succeeded()
	f.seen, f.steady = true, true
	return nil
}

func (f *feed) hold() {
	if f.seen || f.targetSize() == f.delivered {
		return
	}
	f.begin()
	f.deliver(surface.Blank(f.targetSize()), time.Now())
}

func (f *feed) deliver(taken *surface.Surface, shownAt time.Time) {
	f.delivered = taken.Size()
	f.waiting.Put(picture{Surface: taken, CapturedAt: shownAt})
}

func (f *feed) begin() {
	if !f.begun {
		f.begun = true
		f.started <- f.targetSize()
	}
}

func (f *feed) targetSize() media.Size {
	return pipeline.Fit(f.screen.size(), f.wanted.Limit, min(f.wanted.Area, f.largestArea()))
}

func (f *feed) pause(ctx context.Context, delay time.Duration) {
	select {
	case f.wanted = <-f.demands:
	default:
	}
	if delay <= 0 {
		return
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case f.wanted = <-f.demands:
	case <-timer.C:
	}
}

func (f *feed) Size() media.Size { return f.size }

func (f *feed) Pictures() <-chan picture { return f.waiting }

func (f *feed) Failed() <-chan error { return f.failures }

func (f *feed) Adjust(wanted pipeline.Demand) { f.demands.Set(wanted) }

func (f *feed) Close() {
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		f.capturing.Stop()
		f.waiting.Discard()
	}()
	select {
	case <-stopped:
	case <-time.After(longestStop):
		slog.Warn("not waiting for the screen capture to stop")
	}
}
