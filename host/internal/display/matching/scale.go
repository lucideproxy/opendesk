package matching

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/display"
)

const scaleSettle = 2 * time.Second

type Scale struct {
	Percent int   `json:"percent"`
	Step    int32 `json:"step"`
	Lowest  int32 `json:"lowest"`
}

func (s Scale) at(percent int) Scale {
	return Scale{Percent: percent, Step: s.Lowest + int32(slices.Index(ScalePercents(), percent)), Lowest: s.Lowest}
}

func (s Scale) matches(now Scale, sameMode bool) bool {
	return s.Percent != 0 && (s.Step == now.Step || sameMode && s.Percent == now.Percent && s.Lowest != now.Lowest)
}

type scaling struct {
	Original Scale `json:"original"`
	Shown    Scale `json:"shown"`
	Pending  Scale `json:"pending,omitzero"`
}

func (s scaling) changed() bool {
	return s.Pending.Percent != 0 || s.Shown.Step != s.Original.Step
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
	now, maximum, err := m.system.ReadScale(screen)
	percent := now.Percent
	if err != nil || !slices.Contains(ScalePercents(), percent) || percent > maximum ||
		now.at(percent).Step != now.Step || percent != int(math.Round(scale*100)) {
		m.log.Debug("Windows scale is unavailable or custom", "error", err)
		return scaling{}
	}
	return scaling{Original: now, Shown: now}
}

func (m *Matcher) readScale(target *activeChange) (int, error) {
	s := &target.DPI
	now, maximum, err := m.system.ReadScale(target.Screen)
	if err != nil {
		return 0, fmt.Errorf("read Windows scale: %w", err)
	}
	sameMode := true
	if now.Lowest != s.Shown.Lowest && now.Step != s.Shown.Step {
		mode, err := m.system.Current(target.Screen)
		if err != nil {
			return 0, err
		}
		sameMode = mode.LooksLike(target.Shown)
	}
	switch {
	case s.Pending.matches(now, sameMode):
		s.Shown = now
	case s.Shown.matches(now, sameMode):
		if s.Pending.Percent != 0 && time.Now().Before(target.confirmBy) {
			return 0, ErrScalePending
		}
		s.Shown = now
	default:
		m.log.Info("leaving Windows scale alone because somebody changed it", "percent", now.Percent)
		*s = scaling{}
	}
	s.Pending = Scale{}
	target.confirmBy = time.Time{}
	m.save()
	return maximum, nil
}

func (m *Matcher) settledScale(target *activeChange) (int, error) {
	deadline := time.Now().Add(scaleSettle)
	for {
		maximum, err := m.readScale(target)
		if err == nil || errors.Is(err, ErrAway) {
			return maximum, err
		}
		if !time.Now().Before(deadline) {
			if errors.Is(err, ErrCustomScale) && target.DPI.Pending.Percent == 0 {
				target.DPI = scaling{}
				m.save()
				return 0, nil
			}
			return 0, err
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func (m *Matcher) fitScale(target *activeChange, size display.Size) error {
	s := &target.DPI
	if s.Original.Percent == 0 {
		return nil
	}
	maximum, err := m.settledScale(target)
	if err != nil || s.Original.Percent == 0 {
		return err
	}
	want := scaleFor(size, target.Shown, s.Shown.Percent, maximum)
	if want == s.Shown.Percent {
		return nil
	}
	return m.setScale(target, want)
}

func (m *Matcher) restoreScale(target *activeChange) error {
	s := &target.DPI
	if !s.changed() {
		return nil
	}
	maximum, err := m.settledScale(target)
	if err != nil || !s.changed() {
		return err
	}
	steps := ScalePercents()
	index := int(s.Original.Step) - int(s.Shown.Lowest)
	if index < 0 || index >= len(steps) || steps[index] > maximum {
		return fmt.Errorf("%w: the original scale step %d is unavailable on this display", ErrAway, s.Original.Step)
	}
	return m.setScale(target, steps[index])
}

func (m *Matcher) setScale(target *activeChange, percent int) error {
	s := &target.DPI
	before := s.Shown
	s.Pending = before.at(percent)
	if s.Pending.Step != s.Original.Step {
		if err := m.persist(); err != nil {
			s.Pending = Scale{}
			return fmt.Errorf("save the original Windows scale: %w", err)
		}
	}
	failure := m.system.SetScalePercent(target.Screen, before, percent)
	if errors.Is(failure, ErrScalePending) {
		target.confirmBy = time.Now().Add(scaleSettle)
		return failure
	}
	if errors.Is(failure, ErrScaleChanged) {
		m.log.Info("leaving Windows scale alone because somebody changed it", "error", failure)
		*s = scaling{}
		m.save()
		return nil
	}
	if _, err := m.readScale(target); err != nil {
		return errors.Join(failure, err)
	}
	if s.Shown.Percent != percent {
		if failure != nil {
			return fmt.Errorf("change Windows scale to %d%%: %w", percent, failure)
		}
		return fmt.Errorf("couldn't verify Windows scale at %d%%", percent)
	}
	m.log.Info("changed Windows scale", "from", before.Percent, "to", percent)
	return nil
}
