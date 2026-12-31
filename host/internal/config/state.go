package config

import (
	"errors"
	"io/fs"
	"path/filepath"
)

type State struct {
	Name              string `json:"name,omitempty"`
	StartAtLoginAsked bool   `json:"startAtLoginAsked,omitempty"`
	VirtualMonitor    bool   `json:"virtualMonitor,omitempty"`
	VirtualMonitorOff bool   `json:"virtualMonitorOff,omitempty"`
	SoundSharing      bool   `json:"soundSharing,omitempty"`
}

func (s *State) ChooseVirtualMonitor(enabled bool) {
	s.VirtualMonitor, s.VirtualMonitorOff = enabled, !enabled
}

func (s State) UsesVirtualMonitor(byDefault bool) bool {
	return s.VirtualMonitor || byDefault && !s.VirtualMonitorOff
}

type Folder string

func OpenFolder(path string) (Folder, error) {
	absolute, err := filepath.Abs(path)
	return Folder(absolute), err
}

func (f Folder) statePath() string { return filepath.Join(string(f), "host.json") }

func (f Folder) lockPath() string { return filepath.Join(string(f), "host.lock") }

func (f Folder) DisplayRecordPath() string { return filepath.Join(string(f), "display.json") }

func (f Folder) InputLogPath() string { return filepath.Join(string(f), "input.jsonl") }

func (f Folder) Load() (State, error) {
	var state State
	if err := ReadFile(f.statePath(), &state); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return State{}, err
	}
	return state, nil
}

func (f Folder) Save(state State) error { return WriteFile(f.statePath(), state) }

func (f Folder) Clear() error { return RemoveFile(f.statePath()) }
