package config

import (
	"errors"
	"os"
	"time"

	"golang.org/x/sys/windows"
)

const (
	replaceAttempts = 20
	replacePause    = 50 * time.Millisecond
)

func replaceFile(draft, path string) error {
	for attempt := 1; ; attempt++ {
		err := os.Rename(draft, path)
		inUse := errors.Is(err, windows.ERROR_ACCESS_DENIED) || errors.Is(err, windows.ERROR_SHARING_VIOLATION)
		if !inUse || attempt == replaceAttempts {
			return err
		}
		time.Sleep(replacePause)
	}
}
