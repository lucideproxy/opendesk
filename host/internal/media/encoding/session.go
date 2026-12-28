package encoding

import (
	"errors"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/media/h264"
	"github.com/lucideproxy/opendesk/host/internal/media/pipeline"
	"github.com/lucideproxy/opendesk/host/internal/media/surface"
)

const (
	firstPatience  = 2 * time.Second
	usualPatience  = 500 * time.Millisecond
	mostUnanswered = 3
	pollInterval   = time.Millisecond / 2
)

var (
	errHeldBack = errors.New("the encoder holds pictures back")
	errLate     = errors.New("the encoder returned a picture too late")
	errBusy     = errors.New("the encoder accepts no more pictures")
)

type session struct {
	Transform
	stream       *h264.Stream
	interval     time.Duration
	started      time.Time
	latest       time.Duration
	answered     bool
	answersLater bool
	unanswered   int
	silentSince  time.Time
}

func NewSession(transform Transform, settings pipeline.EncoderSettings) Session {
	return &session{
		Transform: transform,
		stream:    h264.NewStream(settings.Size, settings.Profile, transform.Header),
		interval:  pipeline.FrameInterval(settings.FPS),
		started:   time.Now(),
	}
}

func (s *session) Encode(shown *surface.Surface) (pipeline.AccessUnit, error) {
	submitted := time.Now()
	deadline := submitted.Add(s.patience())
	if err := s.submit(shown, deadline); err != nil {
		return pipeline.AccessUnit{}, err
	}
	for wantsAnother := false; ; {
		unit, err := s.collect()
		if err == nil {
			s.answered, s.unanswered = true, 0
			s.answersLater = s.answersLater || wantsAnother
			return unit, nil
		}
		if !errors.Is(err, ErrNothingYet) {
			return pipeline.AccessUnit{}, err
		}
		wantsAnother = wantsAnother || errors.Is(err, ErrNeedsPicture)
		pointless := wantsAnother && s.answered && !s.answersLater
		if pointless || !pauseUntil(deadline) {
			return s.missed(submitted)
		}
	}
}

func (s *session) patience() time.Duration {
	if s.answered {
		return usualPatience
	}
	return firstPatience
}

func (s *session) missed(submitted time.Time) (pipeline.AccessUnit, error) {
	if s.unanswered == 0 {
		s.silentSince = submitted
	}
	s.unanswered++
	silent := s.unanswered > mostUnanswered && time.Since(s.silentSince) >= usualPatience
	if !s.answered || silent {
		return pipeline.AccessUnit{}, errHeldBack
	}
	return pipeline.AccessUnit{}, nil
}

func (s *session) submit(shown *surface.Surface, deadline time.Time) error {
	at := max(time.Since(s.started), s.latest+s.interval/4)
	for refused := false; ; {
		if refused || s.unanswered > 0 {
			if err := s.rejectLeftovers(); err != nil {
				return err
			}
		}
		accepting, _, err := s.Ready()
		if err != nil {
			return err
		}
		if accepting {
			err := s.Put(shown, at, s.interval)
			if !errors.Is(err, ErrNotAccepting) {
				s.latest = at
				return err
			}
			refused = true
		}
		if !pauseUntil(deadline) {
			return errBusy
		}
	}
}

func (s *session) rejectLeftovers() error {
	_, err := s.collect()
	if errors.Is(err, ErrNothingYet) {
		return nil
	}
	if err == nil {
		return errLate
	}
	return err
}

func (s *session) collect() (pipeline.AccessUnit, error) {
	for {
		_, waiting, err := s.Ready()
		if err != nil {
			return pipeline.AccessUnit{}, err
		}
		if !waiting {
			return pipeline.AccessUnit{}, ErrNothingYet
		}
		encoded, err := s.Take()
		if err != nil {
			return pipeline.AccessUnit{}, err
		}
		data, keyframe, err := s.stream.AccessUnit(encoded.Data)
		if err != nil {
			return pipeline.AccessUnit{}, err
		}
		if len(data) == 0 {
			continue
		}
		if s.unanswered > 0 && encoded.At < s.latest-s.interval/8 {
			return pipeline.AccessUnit{}, errLate
		}
		return pipeline.AccessUnit{Data: data, Keyframe: keyframe}, nil
	}
}

func pauseUntil(deadline time.Time) bool {
	if !time.Now().Before(deadline) {
		return false
	}
	time.Sleep(pollInterval)
	return true
}
