package matching

import (
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/display"
)

const retryPause = 2 * time.Second

type Matcher struct {
	system System
	log    *slog.Logger

	lock     sync.Mutex
	record   record
	changes  map[Screen]*activeChange
	settling bool
}

type activeChange struct {
	change
	inUse bool
}

func New(system System, recordPath string, log *slog.Logger) *Matcher {
	return &Matcher{
		system: system, log: log, record: record{path: recordPath}, changes: map[Screen]*activeChange{},
	}
}

func (m *Matcher) Recover() {
	m.lock.Lock()
	defer m.lock.Unlock()
	left, err := m.record.load()
	if err != nil {
		m.log.Warn("the display may still be changed from last time", "error", err)
		return
	}
	for _, found := range left {
		m.changes[found.Screen] = &activeChange{change: found}
	}
	m.settleLater()
}

func (m *Matcher) Open(size display.Size) (display.Monitor, error) {
	m.lock.Lock()
	defer m.lock.Unlock()
	screen, scale, err := m.system.Shared()
	if err != nil {
		return nil, fmt.Errorf("find the shared display: %w", err)
	}
	started, err := m.begin(screen, scale)
	if err != nil {
		return nil, err
	}
	opened := &match{matcher: m, change: started}
	if err := m.fit(started, size); err != nil {
		return nil, errors.Join(err, opened.release())
	}
	return opened, nil
}

func (m *Matcher) begin(screen Screen, scale float64) (*activeChange, error) {
	if left := m.changes[screen]; left != nil {
		touched, err := m.isTouched(left)
		if err != nil {
			return nil, err
		}
		if !touched {
			left.inUse = true
			return left, nil
		}
		if left.DPI.changed() {
			if err := m.restoreScale(left); err != nil {
				return nil, err
			}
			shared, restored, err := m.system.Shared()
			if err != nil || shared != screen {
				return nil, errors.Join(ErrAway, err)
			}
			scale = restored
		}
	}
	current, err := m.system.Current(screen)
	if err != nil {
		return nil, fmt.Errorf("read the resolution: %w", err)
	}
	started := &activeChange{
		change: change{Screen: screen, Scale: scale, Original: current, Shown: current}, inUse: true,
	}
	started.DPI = m.initialScale(screen, scale)
	m.noteSaved(started)
	m.changes[screen] = started
	m.save()
	return started, nil
}

func (m *Matcher) settleLater() {
	if m.settling || len(m.changes) == 0 {
		return
	}
	m.settling = true
	go func() {
		for !m.settle() {
			time.Sleep(retryPause)
		}
	}()
}

func (m *Matcher) settle() (done bool) {
	m.lock.Lock()
	defer m.lock.Unlock()
	done = true
	for _, left := range m.changes {
		if left.inUse {
			continue
		}
		if err := m.undo(left); err != nil {
			m.log.Debug("the display can't be put back yet", "error", err)
			done = false
		}
	}
	m.settling = !done
	return done
}

func (m *Matcher) save() {
	if err := m.persist(); err != nil {
		m.log.Warn("couldn't update the display recovery file", "error", err)
	}
}

func (m *Matcher) persist() error {
	var made []change
	for _, active := range m.changes {
		if active.isMade() {
			made = append(made, active.change)
		}
	}
	return m.record.save(made)
}
