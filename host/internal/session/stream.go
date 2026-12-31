package session

import (
	"errors"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/input"
	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/protocol"
)

const statsInterval = time.Second

func (a *attempt) stream(failed func(error)) {
	a.capture.onLateStop(failed)
	a.tasks.Go(func() { a.pipeline.run(a.ctx) })
	a.tasks.Go(func() { a.keyframes.run(a.ctx, a.capture.requestKeyframe) })
	a.tasks.Go(a.sendStats)
	a.peripherals.Go(func() { a.gamepad.run(a.ctx) })
	if a.sound != nil {
		a.peripherals.Go(func() {
			if err := a.sound.run(a.ctx); err != nil {
				failed(err)
			}
		})
	}
	a.tasks.Go(func() {
		a.openInput()
		if err := a.captureScreen(); errors.Is(err, media.ErrStoppedByUser) {
			failed(err)
		} else if err != nil && a.ctx.Err() == nil {
			a.config.OnProblem(ProblemScreen, err)
			failed(err)
		}
	})
}

func (a *attempt) openInput() {
	if a.config.OpenInjector == nil || !a.viewer.CanControl() {
		return
	}
	injector, err := a.config.OpenInjector()
	if err == nil {
		err = a.input.attach(injector)
	}
	if err != nil {
		a.log.Warn("input is unavailable", "error", err)
		a.tell(protocol.Notice{Code: protocol.NoticeInputPermission})
	}
	a.config.OnProblem(ProblemInput, err)
}

func (a *attempt) reportInput(err error) {
	switch {
	case err == nil:
		if a.inputDenied.Swap(false) {
			a.config.OnProblem(ProblemInput, nil)
		}
	case !errors.Is(err, input.ErrPermission):
		a.log.Debug("an input event failed", "error", err)
	case !a.inputDenied.Swap(true):
		a.log.Warn("input permission was taken away")
		a.tell(protocol.Notice{Code: protocol.NoticeInputPermission})
		a.config.OnProblem(ProblemInput, err)
	}
}

func (a *attempt) reportSound(err error) { a.config.OnProblem(ProblemSound, err) }

func (a *attempt) captureScreen() error {
	a.monitor.Enter()
	defer a.monitor.Leave()
	for _, ready := range []<-chan struct{}{a.previous, a.track.bound} {
		select {
		case <-a.ctx.Done():
			return nil
		case <-ready:
		}
	}
	a.monitor.Ready(a.ctx)
	feed := a.watchCursor()
	a.capture.hideCursor(feed != nil)
	stopped, err := a.startCapture()
	if err != nil {
		if feed != nil {
			feed.lose()
		}
		return a.explainCapture(err)
	}
	a.config.OnProblem(ProblemScreen, nil)
	if feed != nil {
		a.tasks.Go(func() { feed.run(a.ctx) })
		select {
		case <-a.ctx.Done():
			return a.endCapture(stopped)
		case err := <-stopped:
			return a.explainStop(err)
		case <-feed.lost:
		}
		if a.ctx.Err() != nil {
			return a.endCapture(stopped)
		}
		if stopped, err = a.recaptureWithCursor(feed, stopped); err != nil {
			return a.explainCapture(err)
		}
	}
	select {
	case <-a.ctx.Done():
		return a.endCapture(stopped)
	case err := <-stopped:
		return a.explainStop(err)
	}
}

func (a *attempt) startCapture() (<-chan error, error) {
	stopped, err := a.capture.start(a.ctx, a.config.OpenSource, a.pipeline.deliver)
	if err == nil || a.ctx.Err() != nil || isRefusal(err) || !a.monitor.GiveUp(err) {
		return stopped, err
	}
	a.monitor.Ready(a.ctx)
	return a.capture.start(a.ctx, a.config.OpenSource, a.pipeline.deliver)
}

func isRefusal(err error) bool {
	return errors.Is(err, media.ErrPermission) || errors.Is(err, media.ErrStoppedByUser)
}

func (a *attempt) endCapture(stopped <-chan error) (stoppedByUser error) {
	if err := a.capture.closeSource(); err != nil {
		a.log.Warn("could not stop the screen source", "error", err)
	}
	return media.UserStop(stopped)
}

func (a *attempt) recaptureWithCursor(feed *cursorFeed, stopped <-chan error) (<-chan error, error) {
	defer feed.returnToVideo()
	a.capture.hideCursor(false)
	if err := a.endCapture(stopped); err != nil {
		return nil, err
	}
	return a.startCapture()
}

func (a *attempt) explainCapture(err error) error {
	if errors.Is(err, media.ErrStoppedByUser) || !errors.Is(err, media.ErrPermission) {
		return err
	}
	a.log.Warn("screen capture permission is missing")
	a.withholdControl()
	a.tell(protocol.Notice{Code: protocol.NoticeScreenPermission})
	a.config.OnProblem(ProblemScreen, err)
	return nil
}

func (a *attempt) explainStop(err error) error {
	if errors.Is(err, media.ErrPermission) {
		a.tell(protocol.Notice{Code: protocol.NoticeScreenPermission})
	}
	return err
}

func (a *attempt) sendStats() {
	ticker := time.NewTicker(statsInterval)
	defer ticker.Stop()
	measuredAt := time.Now()
	for {
		select {
		case <-a.ctx.Done():
			return
		case now := <-ticker.C:
			a.tell(a.pipeline.counters.take(now.Sub(measuredAt)))
			measuredAt = now
		}
	}
}

func (c *pipelineCounters) take(elapsed time.Duration) protocol.Stats {
	frames, sent, encodeTime := c.frames.Swap(0), c.bytes.Swap(0), c.encodeTime.Swap(0)
	stats := protocol.Stats{
		FPS:  float64(frames) / elapsed.Seconds(),
		Kbps: float64(sent*bitsPerByte) / bitsPerKilobit / elapsed.Seconds(),
	}
	if frames > 0 {
		stats.EncodeMs = float64(encodeTime) / float64(frames) / float64(time.Millisecond)
	}
	return stats
}
