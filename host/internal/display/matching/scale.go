package matching

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/display"
)

type scaling struct {
	Original int `json:"original"`
	Shown    int `json:"shown"`
	Pending  int `json:"pending,omitzero"`
}

func (s scaling) changed() bool {
	return s.Pending != 0 || s.Shown != s.Original
}

func ScalePercents() []int {
	return []int{100, 125, 150, 175, 200, 225, 250, 300, 350, 400, 450, 500}
}

func scaleFor(size display.Size, mode Mode, current, maximum int) int {
	view := pixels(size, 1, mode)
	fit := 100 * max(float64(mode.Width)/view.width, float64(mode.Height)/view.height)
	cost := func(percent int) float64 { return math.Abs(math.Log(fit / float64(percent))) }
	const margin = 0.04
	best, score := current, cost(current)-margin
	for _, percent := range ScalePercents() {
		if percent > maximum || min(mode.Width, mode.Height)*100 < leastShortSide*percent ||
			max(mode.Width, mode.Height)*100 < leastLongSide*percent {
			break
		}
		if next := cost(percent); next < score {
			best, score = percent, next
		}
	}
	return best
}

func (m *Matcher) initialScale(screen Screen, scale float64) scaling {
	if screen.Monitor == "" {
		return scaling{}
	}
	percent, maximum, err := m.system.ScalePercent(screen)
	if err != nil || !slices.Contains(ScalePercents(), percent) || percent > maximum ||
		percent != int(math.Round(scale*100)) {
		m.log.Debug("Windows scale is unavailable or custom", "error", err)
		return scaling{}
	}
	return scaling{Original: percent, Shown: percent}
}

func (m *Matcher) readScale(target *activeChange) (int, error) {
	s := &target.DPI
	now, maximum, err := m.system.ScalePercent(target.Screen)
	if err != nil {
		return 0, fmt.Errorf("read Windows scale: %w", err)
	}
	if s.Pending != 0 && now == s.Pending {
		s.Shown = now
	}
	s.Pending = 0
	if now != s.Shown {
		m.log.Info("leaving Windows scale alone because somebody changed it", "percent", now)
		*s = scaling{}
	}
	m.save()
	return maximum, nil
}

func (m *Matcher) fitScale(target *activeChange, size display.Size) error {
	if target.DPI.Original == 0 {
		return nil
	}
	maximum, err := m.readScale(target)
	for retry := 0; err != nil && retry < 2 && !errors.Is(err, ErrAway); retry++ {
		time.Sleep(50 * time.Millisecond)
		maximum, err = m.readScale(target)
	}
	if err != nil || target.DPI.Original == 0 {
		return err
	}
	want := scaleFor(size, target.Shown, target.DPI.Shown, maximum)
	if want == target.DPI.Shown {
		return nil
	}
	return m.setScale(target, want)
}

func (m *Matcher) restoreScale(target *activeChange) error {
	if !target.DPI.changed() {
		return nil
	}
	if _, err := m.readScale(target); err != nil || !target.DPI.changed() {
		return err
	}
	return m.setScale(target, target.DPI.Original)
}

func (m *Matcher) setScale(target *activeChange, percent int) error {
	s := &target.DPI
	before := s.Shown
	s.Pending = percent
	if percent != s.Original {
		if err := m.persist(); err != nil {
			s.Pending = 0
			return fmt.Errorf("save the original Windows scale: %w", err)
		}
	}
	failure := m.system.SetScalePercent(target.Screen, before, percent)
	if errors.Is(failure, ErrScaleChanged) {
		m.log.Info("leaving Windows scale alone because somebody changed it", "error", failure)
		*s = scaling{}
		m.save()
		return nil
	}
	if _, err := m.readScale(target); err != nil {
		return errors.Join(failure, err)
	}
	if s.Shown != percent {
		if failure != nil {
			return fmt.Errorf("change Windows scale to %d%%: %w", percent, failure)
		}
		return fmt.Errorf("couldn't verify Windows scale at %d%%", percent)
	}
	m.log.Info("changed Windows scale", "from", before, "to", percent)
	return nil
}
