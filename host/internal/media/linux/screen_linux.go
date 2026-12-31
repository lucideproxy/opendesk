package linux

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"strconv"
	"time"

	"github.com/jezek/xgb/xproto"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/pipeline"
	"github.com/lucideproxy/opendesk/host/internal/media/surface"
	"github.com/lucideproxy/opendesk/host/internal/x11"
)

type screen struct {
	display    *x11.Display
	hideCursor bool
	initial    media.Size
	waiting    pipeline.Mailbox[*surface.Surface]
	demands    pipeline.Latest[pipeline.Demand]
	failures   chan error
	task       *pipeline.Task

	wanted           pipeline.Demand
	current          capture
	process          *process
	images           surface.Images
	previous         []byte
	reviewAt, wakeAt time.Time
}

type capture struct {
	desktop, video media.Size
	fps            int
}

func openScreen(ctx context.Context, config media.Config, wanted pipeline.Demand) (feed, error) {
	display, err := x11.Open()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", media.ErrUnavailable, err)
	}
	s := &screen{
		display: display, hideCursor: config.HideCursor, wanted: wanted,
		waiting: pipeline.NewMailbox[*surface.Surface](), demands: pipeline.NewLatest[pipeline.Demand](), failures: make(chan error, 1),
	}
	if err := s.next(ctx); err != nil {
		s.release()
		return nil, fmt.Errorf("%w: %w", media.ErrUnavailable, err)
	}
	s.initial = s.current.video
	s.task = pipeline.Launch(ctx, s.run)
	return s, nil
}

func (s *screen) run(ctx context.Context) {
	defer s.release()
	var recovery pipeline.Recovery
	for ctx.Err() == nil {
		if err := s.next(ctx); err != nil {
			if ctx.Err() != nil {
				return
			}
			if recovery.Exhausted() {
				s.failures <- fmt.Errorf("%w: %w", media.ErrUnavailable, err)
				return
			}
			slog.Debug("retrying X11 capture", "error", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(pipeline.RetryDelay):
			}
			continue
		}
		recovery.Succeeded()
	}
}

func (s *screen) next(ctx context.Context) error {
	select {
	case s.wanted = <-s.demands:
		s.reviewAt = time.Time{}
	default:
	}
	if s.process == nil || !time.Now().Before(s.reviewAt) {
		if err := s.prepare(ctx); err != nil {
			return err
		}
	}
	image := s.images.Take(s.current.video)
	timer := time.AfterFunc(processTimeout, s.process.cancel)
	_, err := io.ReadFull(s.process.output, image.Data)
	timer.Stop()
	if err != nil {
		s.images.Return(image)
		err = s.process.stop(err)
		s.process = nil
		return fmt.Errorf("read X11 desktop: %w", err)
	}
	if bytes.Equal(s.previous, image.Data) {
		s.images.Return(image)
		return nil
	}
	s.previous = append(s.previous[:0], image.Data...)
	s.waiting.Put(pipeline.Picture[*surface.Surface]{
		Surface: surface.InMemory(image, func() { s.images.Return(image) }), CapturedAt: time.Now(),
	})
	return nil
}

func (s *screen) prepare(ctx context.Context) error {
	desktop, err := s.display.Size()
	if err != nil {
		return err
	}
	now := time.Now()
	if !now.Before(s.wakeAt) {
		if err := xproto.ForceScreenSaverChecked(s.display.Conn, xproto.ScreenSaverReset).Check(); err != nil {
			slog.Debug("could not wake the X11 display", "error", err)
		}
		s.wakeAt = now.Add(15 * time.Second)
	}
	s.reviewAt = now.Add(250 * time.Millisecond)
	size := pipeline.Fit(desktop, s.wanted.Limit, s.wanted.Area)
	next := capture{desktop: desktop, video: size, fps: pipeline.AllowedFrameRate(size, s.wanted.FPS)}
	if s.process != nil {
		if next == s.current {
			return nil
		}
		s.process.close()
		s.process = nil
	}
	draw := "1"
	if s.hideCursor {
		draw = "0"
	}
	args := []string{
		"-f", "x11grab", "-video_size", dimensions(desktop), "-framerate", strconv.Itoa(next.fps),
		"-draw_mouse", draw, "-i", s.display.Name,
		"-vf", fmt.Sprintf("scale=%d:%d:flags=fast_bilinear:out_color_matrix=bt709:out_range=tv", size.Width, size.Height),
		"-threads", "1", "-pix_fmt", "nv12", "-f", "rawvideo", "pipe:1",
	}
	p, err := startFFmpeg(ctx, s.display.Environment(), args, false)
	if err != nil {
		return err
	}
	s.current, s.process, s.previous = next, p, nil
	return nil
}

func (s *screen) release() {
	if s.process != nil {
		s.process.close()
	}
	s.display.Close()
}

func (s *screen) Size() media.Size { return s.initial }

func (s *screen) Pictures() <-chan pipeline.Picture[*surface.Surface] { return s.waiting }

func (s *screen) Failed() <-chan error { return s.failures }

func (s *screen) Adjust(wanted pipeline.Demand) { s.demands.Set(wanted) }

func (s *screen) Close() {
	s.task.Stop()
	s.waiting.Discard()
}
