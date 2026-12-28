//go:build windows

package windows

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/lucideproxy/opendesk/host/internal/autostart"
	"golang.org/x/sys/windows/registry"
)

const (
	entry        = "OpenDesk"
	programsKey  = `Software\Microsoft\Windows\CurrentVersion\Run`
	decisionsKey = `Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run`
	turnedOffBit = 1
)

type Setting struct {
	root    registry.Key
	command string
}

var _ autostart.Setting = (*Setting)(nil)

func New(executable string) *Setting {
	return &Setting{root: registry.CURRENT_USER, command: `"` + executable + `" ` + autostart.LaunchFlag}
}

func StartedAtLogin(arguments []string) bool {
	return slices.Contains(arguments, autostart.LaunchFlag)
}

func (s *Setting) Enabled() (bool, error) {
	registered, err := s.registered()
	if err != nil || !registered {
		return false, err
	}
	turnedOff, err := s.turnedOffInSystemSettings()
	return !turnedOff, err
}

func (s *Setting) SetEnabled(enabled bool) error {
	if !enabled {
		if err := s.remove(programsKey); err != nil {
			return fmt.Errorf("turn off start at login: %w", err)
		}
		return nil
	}
	if err := errors.Join(s.register(), s.remove(decisionsKey)); err != nil {
		return fmt.Errorf("turn on start at login: %w", err)
	}
	return nil
}

func (s *Setting) registered() (bool, error) {
	var command string
	found, err := s.read(programsKey, func(key registry.Key) (err error) {
		command, _, err = key.GetStringValue(entry)
		return err
	})
	return found && strings.EqualFold(command, s.command), err
}

func (s *Setting) turnedOffInSystemSettings() (bool, error) {
	var decision []byte
	found, err := s.read(decisionsKey, func(key registry.Key) (err error) {
		decision, _, err = key.GetBinaryValue(entry)
		return err
	})
	return found && len(decision) > 0 && decision[0]&turnedOffBit != 0, err
}

func (s *Setting) read(path string, value func(registry.Key) error) (found bool, err error) {
	key, err := registry.OpenKey(s.root, path, registry.QUERY_VALUE)
	if err == nil {
		err = errors.Join(value(key), key.Close())
	}
	if errors.Is(err, registry.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read the startup apps: %w", err)
	}
	return true, nil
}

func (s *Setting) register() error {
	key, _, err := registry.CreateKey(s.root, programsKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	return errors.Join(key.SetStringValue(entry, s.command), key.Close())
}

func (s *Setting) remove(path string) error {
	key, err := registry.OpenKey(s.root, path, registry.SET_VALUE)
	if err == nil {
		err = errors.Join(key.DeleteValue(entry), key.Close())
	}
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	return err
}
