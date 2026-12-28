package main

import (
	"errors"
	"os"
	"runtime/debug"

	"github.com/lucideproxy/opendesk/host/internal/config"
)

func pinHome() error {
	home, err := config.AccountHome()
	if err != nil {
		return err
	}
	return errors.Join(os.Setenv("HOME", home), os.Unsetenv("CFFIXED_USER_HOME"))
}

func handedOver(error) bool { return false }

func showFailure(error) {}

func recordCrashes(file *os.File) error { return debug.SetCrashOutput(file, debug.CrashOptions{}) }
