package matching

import (
	"fmt"

	"github.com/lucideproxy/opendesk/host/internal/display"
)

func (c *change) isMade() bool { return !c.Shown.LooksLike(c.Original) }

func (m *Matcher) fit(target *activeChange, size display.Size) error {
	offered, err := m.system.Modes(target.Screen)
	if err != nil {
		return fmt.Errorf("list the resolutions: %w", err)
	}
	for _, mode := range better(pixels(size, target.Scale), target.Shown, target.Original, offered) {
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
	before, apply := target.Shown, m.system.Show
	if mode == target.Original {
		apply = m.system.PutBack
	}
	target.Shown = mode
	if target.isMade() {
		if err := m.persist(); err != nil {
			target.Shown = before
			return fmt.Errorf("save the original display mode: %w", err)
		}
	}
	defer m.save()
	failure := apply(target.Screen, mode)
	now, err := m.system.Current(target.Screen)
	switch {
	case err == nil:
		target.Shown = now
	case failure != nil:
		target.Shown = before
	}
	m.noteSaved(target)
	if failure != nil {
		return fmt.Errorf("change the resolution to %v: %w", mode, failure)
	}
	if !target.Shown.LooksLike(mode) {
		return fmt.Errorf("the display shows %v instead of %v", target.Shown, mode)
	}
	m.log.Info("changed the resolution", "from", before, "to", target.Shown)
	return nil
}

func (m *Matcher) undo(target *activeChange) error {
	if target.isMade() {
		touched, err := m.isTouched(target)
		if err != nil {
			return err
		}
		if touched {
			m.log.Info("not putting the resolution back because somebody changed it")
		} else if err := m.show(target, target.Original); err != nil {
			return err
		}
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
