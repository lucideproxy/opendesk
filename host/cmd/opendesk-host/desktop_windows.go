package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/lucideproxy/opendesk/host/internal/config"
	traywindows "github.com/lucideproxy/opendesk/host/internal/tray/windows"
	"golang.org/x/sys/windows"
)

func pinHome() error { return nil }

func handedOver(err error) bool {
	return errors.Is(err, config.ErrRunning) && traywindows.ShowRunning()
}

func showFailure(err error) { traywindows.ShowFailure(err.Error()) }

func recordCrashes(file *os.File) error {
	self := windows.CurrentProcess()
	var kept windows.Handle
	err := windows.DuplicateHandle(self, windows.Handle(file.Fd()), self, &kept, 0, false, windows.DUPLICATE_SAME_ACCESS)
	if err != nil {
		return fmt.Errorf("keep the crash log open: %w", err)
	}
	return windows.SetStdHandle(windows.STD_ERROR_HANDLE, kept)
}
