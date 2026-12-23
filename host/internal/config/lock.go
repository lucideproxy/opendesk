package config

import (
	"errors"
	"fmt"
	"os"
)

var ErrRunning = errors.New("Dididesk is already running with these settings")

func (f Folder) Lock() (release func() error, err error) {
	if err := os.MkdirAll(string(f), privateFolder); err != nil {
		return nil, fmt.Errorf("create config folder: %w", err)
	}
	return lockFile(f.lockPath())
}
