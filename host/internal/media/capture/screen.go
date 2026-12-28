package capture

import (
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/surface"
)

const displayCheckInterval = 250 * time.Millisecond

type screen struct {
	system     System
	hideCursor bool
	route      route
	display    Display
	checkAt    time.Time
	grabber    Grabber
	copying    bool
	ready      bool
}

func (s *screen) prepare() error {
	now := time.Now()
	if s.grabber != nil && now.Before(s.checkAt) {
		return nil
	}
	s.checkAt = now.Add(displayCheckInterval)
	display, err := s.system.Display()
	if err != nil {
		s.close()
		return fmt.Errorf("find the screen: %w", err)
	}
	if display != s.display {
		s.close()
		s.display = display
	}
	if s.grabber == nil {
		return s.open(now)
	}
	if s.copying && !s.route.copies(now) {
		s.stopCopying(now)
	}
	return nil
}

func (s *screen) open(now time.Time) error {
	if !s.route.copies(now) {
		grabber, err := s.system.Duplicate(s.display, s.hideCursor)
		if err == nil {
			s.use(grabber, false)
			return nil
		}
		if !s.needsCopy(err, now) {
			return err
		}
		slog.Warn("copying the screen because it cannot be duplicated", "error", err)
	}
	grabber, err := s.system.Copy(s.display, s.hideCursor)
	if err != nil {
		return err
	}
	s.use(grabber, true)
	return nil
}

func (s *screen) needsCopy(failure error, now time.Time) bool {
	if errors.Is(failure, ErrLocked) {
		s.route.interrupted()
		return false
	}
	s.route.failed(now)
	return s.route.copies(now)
}

func (s *screen) stopCopying(now time.Time) {
	grabber, err := s.system.Duplicate(s.display, s.hideCursor)
	if err != nil {
		slog.Debug("still copying the screen", "error", err)
		s.route.detour(now)
		return
	}
	slog.Info("duplicating the screen again")
	s.close()
	s.use(grabber, false)
}

func (s *screen) use(grabber Grabber, copying bool) {
	s.grabber, s.copying, s.ready = grabber, copying, false
}

func (s *screen) next(wait time.Duration) (shownAt time.Time, changed bool, err error) {
	shownAt, changed, err = s.grabber.Next(wait)
	if err != nil {
		return time.Time{}, false, s.lost(err)
	}
	s.ready = s.ready || changed
	return shownAt, changed, nil
}

func (s *screen) picture(size media.Size) (*surface.Surface, error) {
	taken, err := s.grabber.Picture(size)
	if err != nil {
		return nil, s.lost(err)
	}
	if !s.copying {
		s.route.delivered()
	}
	return taken, nil
}

func (s *screen) lost(cause error) error {
	copying := s.copying
	s.close()
	if !copying && s.needsCopy(cause, time.Now()) {
		slog.Warn("copying the screen because its duplicate broke", "error", cause)
	}
	return cause
}

func (s *screen) size() media.Size {
	if s.grabber == nil {
		return s.display.Size
	}
	return s.grabber.Size()
}

func (s *screen) close() {
	if s.grabber != nil {
		s.grabber.Close()
	}
	s.grabber, s.copying, s.ready = nil, false, false
}
