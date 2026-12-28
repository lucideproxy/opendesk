package main

import (
	"os"
	"runtime/debug"
)

func pinHome() error { return nil }

func handedOver(error) bool { return false }

func showFailure(error) {}

func recordCrashes(file *os.File) error { return debug.SetCrashOutput(file, debug.CrashOptions{}) }
