package pipeline

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/media"
)

const sizeReviewInterval = 500 * time.Millisecond

type stream[S Surface] struct {
	feed       Feed[S]
	controls   *controls
	newEncoder EncoderFactory[S]
	deliver    func(media.Frame)

	sizer       *sizer
	demanded    Demand
	refinement  refinement
	settings    EncoderSettings
	encoder     Encoder[S]
	recovery    Recovery
	retryAt     time.Time
	current     *Picture[S]
	keyframeDue bool
	undelivered bool
	refresh     *time.Timer
}

func (s *stream[S]) run(ctx context.Context) error {
	s.refresh = time.NewTimer(RetryDelay)
	defer s.release()
	reviews := time.NewTicker(sizeReviewInterval)
	defer reviews.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case err := <-s.feed.Failed():
			return err
		case next := <-s.feed.Pictures():
			s.replaceCurrent(next)
		case <-s.controls.changed:
			if err := s.applyControls(); err != nil {
				return err
			}
			continue
		case now := <-reviews.C:
			s.sizer.review(now)
			s.adjustFeed()
			continue
		case <-s.refresh.C:
			if !s.prepareRefresh() {
				continue
			}
		}
		if err := s.applyWaitingControls(); err != nil {
			return err
		}
		if err := s.encodeCurrent(ctx); err != nil {
			return err
		}
	}
}

func (s *stream[S]) prepareRefresh() bool {
	select {
	case next := <-s.feed.Pictures():
		s.replaceCurrent(next)
		return true
	default:
	}
	if s.current == nil || !s.keyframeDue && !s.undelivered && !s.refinement.wanted(time.Now()) {
		return false
	}
	if !s.undelivered {
		s.current.CapturedAt = time.Now()
	}
	return true
}

func (s *stream[S]) replaceCurrent(next Picture[S]) {
	if s.current != nil {
		s.current.Surface.Release()
	}
	s.current = &next
	s.undelivered = true
}

func (s *stream[S]) applyWaitingControls() error {
	select {
	case <-s.controls.changed:
		return s.applyControls()
	default:
		return nil
	}
}

func (s *stream[S]) applyControls() error {
	latest, limit, keyframe := s.controls.take()
	if keyframe {
		s.keyframeDue = true
		s.refresh.Reset(s.refreshDelay())
	}
	s.sizer.setRate(latest)
	s.sizer.setLimit(limit)
	s.adjustFeed()
	if latest == s.rate() {
		return nil
	}
	s.settings.Kbps, s.settings.FPS = latest.kbps, latest.fps
	if s.encoder == nil {
		return nil
	}
	if err := s.encoder.SetRate(latest.kbps, latest.fps); err != nil {
		return s.encoderBroke(err)
	}
	return nil
}

func (s *stream[S]) encodeCurrent(ctx context.Context) error {
	if err := s.ensureEncoder(s.current.Surface.Size()); err != nil {
		return s.encoderBroke(err)
	}
	if s.encoder == nil {
		s.refresh.Reset(time.Until(s.retryAt))
		return nil
	}
	started := time.Now()
	unit, err := s.encoder.Encode(s.current.Surface, s.keyframeDue)
	if errors.Is(err, ErrPictureLost) {
		s.discardCurrent(err)
		return nil
	}
	if err != nil {
		return s.encoderBroke(err)
	}
	encodeTime := time.Since(started)
	s.recovery.Succeeded()
	if unit.Dropped() {
		s.pictureDropped()
		return nil
	}
	s.pictureEncoded(unit, encodeTime)
	if ctx.Err() != nil {
		return nil
	}
	s.deliver(media.Frame{
		Data:       unit.Data,
		Keyframe:   unit.Keyframe,
		Size:       s.settings.Size,
		CapturedAt: s.current.CapturedAt,
		EncodeTime: encodeTime,
	})
	return nil
}

func (s *stream[S]) discardCurrent(reason error) {
	slog.Warn("waiting for a new picture", "error", reason)
	s.closeEncoder()
	s.current.Surface.Release()
	s.current = nil
}

func (s *stream[S]) pictureDropped() {
	if s.undelivered || s.keyframeDue {
		s.refresh.Reset(s.refreshDelay())
		return
	}
	s.refineAfter(FrameInterval(s.settings.FPS))
}

func (s *stream[S]) pictureEncoded(unit AccessUnit, encodeTime time.Duration) {
	now := time.Now()
	if unit.Keyframe {
		s.keyframeDue = false
	}
	s.sizer.encoded(area(s.settings.Size), encodeTime, now)
	delay := FrameInterval(s.settings.FPS)
	if s.undelivered || unit.Keyframe {
		s.undelivered = false
		s.refinement.changed(len(unit.Data), s.rate(), now)
		delay = refineAfter
	} else {
		s.refinement.repeated(len(unit.Data), s.rate(), now)
	}
	if s.keyframeDue {
		s.refresh.Reset(s.refreshDelay())
		return
	}
	s.refineAfter(delay)
}

func (s *stream[S]) refineAfter(delay time.Duration) {
	if s.refinement.wanted(time.Now()) {
		s.refresh.Reset(delay)
	}
}

func (s *stream[S]) adjustFeed() {
	if wanted := s.sizer.demand(); wanted != s.demanded {
		s.demanded = wanted
		s.feed.Adjust(wanted)
	}
}

func (s *stream[S]) rate() rate { return rate{kbps: s.settings.Kbps, fps: s.settings.FPS} }

func (s *stream[S]) ensureEncoder(size media.Size) error {
	if s.encoder != nil && s.settings.Size == size || time.Now().Before(s.retryAt) {
		return nil
	}
	s.closeEncoder()
	s.settings.Size = size
	encoder, err := s.newEncoder(s.settings)
	if err != nil {
		return err
	}
	s.encoder = encoder
	s.sizer.encoderReplaced()
	s.keyframeDue = true
	return nil
}

func (s *stream[S]) encoderBroke(err error) error {
	s.closeEncoder()
	if s.recovery.Exhausted() {
		return fmt.Errorf("video encoder did not recover: %w", err)
	}
	slog.Warn("restarting the video encoder", "error", err)
	s.undelivered = true
	s.retryAt = time.Now().Add(RetryDelay)
	s.refresh.Reset(RetryDelay)
	return nil
}

func (s *stream[S]) refreshDelay() time.Duration {
	return 2 * time.Second / time.Duration(s.settings.FPS)
}

func (s *stream[S]) closeEncoder() {
	if s.encoder != nil {
		s.encoder.Close()
		s.encoder = nil
	}
}

func (s *stream[S]) release() {
	s.refresh.Stop()
	s.feed.Close()
	if s.current != nil {
		s.current.Surface.Release()
	}
	s.closeEncoder()
}
