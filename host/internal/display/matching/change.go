package matching

import (
	"errors"
	"fmt"

	"github.com/lucideproxy/opendesk/host/internal/display"
)

func (c *change) modeChanged() bool { return c.Pending != (Mode{}) || !c.Shown.Matches(c.Original) }

func (c *change) isMade() bool { return c.modeChanged() || c.DPI.changed() }

func (m *Matcher) fit(target *activeChange, size display.Size) error {
	if err := m.fitMode(target, size); err != nil {
		return err
	}
	if err := m.fitScale(target, size); err != nil {
		m.log.Warn("couldn't match Windows scaling, keeping the resolution", "error", err)
	}
	return nil
}

func (m *Matcher) fitMode(target *activeChange, size display.Size) error {
	offered, err := m.system.Modes(target.Screen)
	if err != nil {
		return fmt.Errorf("list the resolutions: %w", err)
	}
	for _, mode := range better(pixels(size, target.Scale, target.Original), target.Shown, target.Original, offered) {
		if err := m.system.Check(target.Screen, mode); err != nil {
			m.log.Debug("skipped a resolution", "mode", mode, "error", err)
			continue
		}
		return m.show(target, mode)
	}
	m.log.Info("no other resolution fits the viewer better", "mode", target.Shown)
	return nil
}

func (m *Matcher) show(target *activeChange, mode Mode) error {
	if target.DPI.Original.Percent != 0 {
		if _, err := m.readScale(target); err != nil {
			m.log.Debug("couldn't check for a manual scale change before switching resolution", "error", err)
		}
	}
	before, apply := target.Shown, m.system.Show
	if mode == target.Original {
		apply = m.system.PutBack
	}
	target.Pending = mode
	if mode != target.Original {
		if err := m.persist(); err != nil {
			target.Pending = Mode{}
			return fmt.Errorf("save the original display mode: %w", err)
		}
	}
	defer m.save()
	failure := apply(target.Screen, mode)
	now, err := m.system.Current(target.Screen)
	if err != nil {
		return fmt.Errorf("verify display mode after the change: %w", errors.Join(failure, err))
	}
	target.Shown, target.Pending = now, Mode{}
	m.noteSaved(target)
	if failure != nil {
		return fmt.Errorf("change the resolution to %v: %w", mode, failure)
	}
	if !target.Shown.Matches(mode) {
		return fmt.Errorf("the display shows %v instead of %v", target.Shown, mode)
	}
	m.log.Info("changed the resolution", "from", before, "to", target.Shown)
	return nil
}

func (m *Matcher) undo(target *activeChange) error {
	if target.modeChanged() {
		touched, err := m.isTouched(target)
		if err != nil {
			return err
		}
		if touched {
			m.log.Debug("not putting the resolution back because somebody changed it")
		} else if target.modeChanged() {
			if err := m.show(target, target.Original); err != nil {
				return err
			}
		}
	}
	if err := m.restoreScale(target); err != nil {
		return err
	}
	delete(m.changes, target.Screen)
	m.save()
	return nil
}

func (m *Matcher) isTouched(target *activeChange) (bool, error) {
	now, err := m.system.Current(target.Screen)
	if err != nil {
		return false, fmt.Errorf("read the resolution: %w", err)
	}
	if target.Pending != (Mode{}) {
		if now.LooksLike(target.Pending) {
			target.Shown = now
		}
		target.Pending = Mode{}
		m.save()
	}
	if !now.LooksLike(target.Shown) {
		return true, nil
	}
	saved, err := m.system.Saved(target.Screen)
	if err != nil {
		m.log.Debug("the saved resolution can't be read", "error", err)
		return false, nil
	}
	return target.Saved != Mode{} && saved != target.Saved, nil
}

func (m *Matcher) noteSaved(target *activeChange) {
	saved, err := m.system.Saved(target.Screen)
	if err != nil {
		m.log.Debug("the saved resolution can't be read", "error", err)
		return
	}
	target.Saved = saved
}
