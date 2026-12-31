package pipeline

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"

	"github.com/lucideproxy/opendesk/host/internal/media"
)

var errAlreadyStarted = errors.New("video source is already started")

type source[S Surface] struct {
	open       FeedOpener[S]
	newEncoder EncoderFactory[S]
	failures   chan error

	lifecycle sync.Mutex
	finished  chan struct{}

	current  sync.Mutex
	cancel   context.CancelFunc
	controls *controls
}

func NewSource[S Surface](open FeedOpener[S], newEncoder EncoderFactory[S]) media.Source {
	return &source[S]{open: open, newEncoder: newEncoder, failures: make(chan error, 1)}
}

func (s *source[S]) Start(ctx context.Context, config media.Config, deliver func(media.Frame)) error {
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

func (s *source[S]) prepare(
	ctx context.Context, config media.Config, deliver func(media.Frame),
) (*stream[S], error) {
	initial := rate{kbps: config.BitrateKbps, fps: config.FPS}
	limit := sizeLimit{size: config.MaxSize, keep: config.KeepSize}
	sizer := newSizer(initial, limit)
	feed, err := s.open(ctx, config, sizer.demand())
	if err != nil {
		return nil, err
	}
	settings := EncoderSettings{Size: feed.Size(), FPS: config.FPS, Kbps: config.BitrateKbps, Profile: config.Profile}
	encoder, err := s.newEncoder(settings)
	if err != nil {
		feed.Close()
		if stopped := media.UserStop(feed.Failed()); stopped != nil {
			return nil, stopped
		}
		return nil, err
	}
	return &stream[S]{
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

func (s *source[S]) launch(ctx context.Context, stream *stream[S]) {
	finished := make(chan struct{})
	s.finished = finished
	go func() {
		defer close(finished)
		err := stream.run(ctx)
		if stopped := media.UserStop(stream.feed.Failed()); stopped != nil {
			err = stopped
		}
		if errors.Is(err, media.ErrStoppedByUser) || err != nil && ctx.Err() == nil {
			s.failures <- err
		}
	}()
}

func (s *source[S]) RequestKeyframe() { s.adjust((*controls).requestKeyframe) }

func (s *source[S]) SetBitrate(kbps int) { s.adjust(func(c *controls) { c.setBitrate(kbps) }) }

func (s *source[S]) SetFrameRate(fps int) { s.adjust(func(c *controls) { c.setFrameRate(fps) }) }

func (s *source[S]) SetMaxSize(size media.Size, keep bool) {
	s.adjust(func(c *controls) { c.setLimit(sizeLimit{size: size, keep: keep}) })
}

func (s *source[S]) Failed() <-chan error { return s.failures }

func (s *source[S]) Close() error {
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

func (s *source[S]) use(cancel context.CancelFunc, controls *controls) {
	s.current.Lock()
	defer s.current.Unlock()
	s.cancel, s.controls = cancel, controls
}

func (s *source[S]) cancelCurrent() {
	s.current.Lock()
	defer s.current.Unlock()
	if s.cancel != nil {
		s.cancel()
	}
}

func (s *source[S]) adjust(change func(*controls)) {
	s.current.Lock()
	defer s.current.Unlock()
	if s.controls != nil {
		change(s.controls)
	}
}

func (s *source[S]) discardOldFailure() {
	select {
	case outdated := <-s.failures:
		slog.Warn("starting again after an unread failure", "error", outdated)
	default:
	}
}
