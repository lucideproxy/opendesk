//go:build darwin

package darwin

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"

	"github.com/lucideproxy/opendesk/host/internal/media"
)

var errAlreadyStarted = errors.New("video source is already started")

type feedOpener func(ctx context.Context, config media.Config, wanted demand) (feed, error)

type source struct {
	open       feedOpener
	newEncoder encoderFactory
	failures   chan error

	lifecycle sync.Mutex
	finished  chan struct{}

	current  sync.Mutex
	cancel   context.CancelFunc
	controls *controls
}

func newSource(open feedOpener, newEncoder encoderFactory) *source {
	return &source{open: open, newEncoder: newEncoder, failures: make(chan error, 1)}
}

func (s *source) Start(ctx context.Context, config media.Config, deliver func(media.Frame)) error {
	s.lifecycle.Lock()
	defer s.lifecycle.Unlock()
	if s.finished != nil {
		return errAlreadyStarted
	}
	if config.FPS <= 0 || config.BitrateKbps <= 0 {
		return fmt.Errorf("invalid video config: %d fps at %d kbps", config.FPS, config.BitrateKbps)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	s.use(cancel, nil)
	stream, err := s.prepare(ctx, config, deliver)
	if err != nil {
		cancel()
		s.use(nil, nil)
		return err
	}
	s.discardOldFailure()
	s.use(cancel, stream.controls)
	s.launch(ctx, stream)
	return nil
}

func (s *source) prepare(ctx context.Context, config media.Config, deliver func(media.Frame)) (*stream, error) {
	initial := rate{kbps: config.BitrateKbps, fps: config.FPS}
	limit := sizeLimit{size: config.MaxSize, keep: config.KeepSize}
	sizer := newSizer(initial, limit)
	feed, err := s.open(ctx, config, sizer.demand())
	if err != nil {
		return nil, err
	}
	settings := encoderSettings{size: feed.size(), fps: config.FPS, kbps: config.BitrateKbps, profile: config.Profile}
	encoder, err := s.newEncoder(settings)
	if err != nil {
		feed.close()
		return nil, err
	}
	return &stream{
		feed:       feed,
		controls:   newControls(initial, limit),
		newEncoder: s.newEncoder,
		deliver:    deliver,
		sizer:      sizer,
		demanded:   sizer.demand(),
		settings:   settings,
		encoder:    encoder,
	}, nil
}

func (s *source) launch(ctx context.Context, stream *stream) {
	finished := make(chan struct{})
	s.finished = finished
	go func() {
		defer close(finished)
		if err := stream.run(ctx); err != nil && ctx.Err() == nil {
			s.failures <- err
		}
	}()
}

func (s *source) RequestKeyframe() { s.adjust((*controls).requestKeyframe) }

func (s *source) SetBitrate(kbps int) { s.adjust(func(c *controls) { c.setBitrate(kbps) }) }

func (s *source) SetFrameRate(fps int) { s.adjust(func(c *controls) { c.setFrameRate(fps) }) }

func (s *source) SetMaxSize(size media.Size, keep bool) {
	s.adjust(func(c *controls) { c.setLimit(sizeLimit{size: size, keep: keep}) })
}

func (s *source) Failed() <-chan error { return s.failures }

func (s *source) Close() error {
	s.cancelCurrent()
	s.lifecycle.Lock()
	defer s.lifecycle.Unlock()
	if s.finished == nil {
		return nil
	}
	s.cancelCurrent()
	<-s.finished
	s.finished = nil
	s.use(nil, nil)
	return nil
}

func (s *source) use(cancel context.CancelFunc, controls *controls) {
	s.current.Lock()
	defer s.current.Unlock()
	s.cancel, s.controls = cancel, controls
}

func (s *source) cancelCurrent() {
	s.current.Lock()
	defer s.current.Unlock()
	if s.cancel != nil {
		s.cancel()
	}
}

func (s *source) adjust(change func(*controls)) {
	s.current.Lock()
	defer s.current.Unlock()
	if s.controls != nil {
		change(s.controls)
	}
}

func (s *source) discardOldFailure() {
	select {
	case outdated := <-s.failures:
		slog.Warn("starting again after an unread failure", "error", outdated)
	default:
	}
}
