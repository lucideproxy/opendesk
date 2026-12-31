package matching

import (
	"errors"
	"fmt"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/display"
)

const (
	closeAttempts = 5
	closePause    = 200 * time.Millisecond
)

type match struct {
	matcher   *Matcher
	change    *activeChange
	leftAlone bool
}

func (f *match) Resize(size display.Size) error {
	m := f.matcher
	m.lock.Lock()
	defer m.lock.Unlock()
	if f.leftAlone {
		return nil
	}
	touched, err := f.isTouched()
	switch {
	case err != nil:
		m.log.Warn("kept the resolution because the display can't be read", "error", err)
	case touched:
		f.leftAlone = true
		m.log.Info("leaving the display alone because somebody changed it")
	default:
		if err := m.fit(f.change, size); err != nil {
			m.log.Warn("kept the resolution because it can't be changed", "error", err)
		}
	}
	return nil
}

func (f *match) isTouched() (bool, error) {
	shared, _, err := f.matcher.system.Shared()
	if err != nil {
		return false, fmt.Errorf("find the shared display: %w", err)
	}
	if shared != f.change.Screen {
		return true, nil
	}
	return f.matcher.isTouched(f.change)
}

func (f *match) Close() error {
	f.matcher.lock.Lock()
	defer f.matcher.lock.Unlock()
	return f.release()
}

func (f *match) release() error {
	f.change.inUse = false
	for attempt := 1; ; attempt++ {
		err := f.matcher.undo(f.change)
		if err == nil {
			return nil
		}
		if attempt == closeAttempts || errors.Is(err, ErrAway) {
			f.matcher.settleLater()
			return fmt.Errorf("put the resolution back later: %w", err)
		}
		time.Sleep(closePause)
	}
}
