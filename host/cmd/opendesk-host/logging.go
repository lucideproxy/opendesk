package main

import (
	"errors"
	"io"
	"log/slog"
	"os"
	"runtime"

	"github.com/lucideproxy/opendesk/host/internal/app/quietlog"
	"github.com/lucideproxy/opendesk/host/internal/config"
)

func openLog(request request) (log *slog.Logger, closeLog func() error) {
	level := &slog.HandlerOptions{Level: request.logLevel}
	if request.command != commandRun || request.options.Headless {
		return newLogger(os.Stderr, level), func() error { return nil }
	}
	file, err := openLogFile(request.options.Folder)
	if err != nil {
		log = newLogger(os.Stderr, level)
		log.Warn("logging to the terminal only", "error", err)
		return log, func() error { return nil }
	}
	log = newLogger(io.MultiWriter(file, os.Stderr), level)
	log.Info("started", "version", version(), "system", runtime.GOOS, "architecture", runtime.GOARCH)
	if request.options.MenuOnly {
		if err := keepCrashes(request.options.Folder); err != nil {
			log.Warn("a crash would not be recorded", "error", err)
		}
	}
	return log, func() error {
		log.Info("stopped")
		return file.Close()
	}
}

func keepCrashes(folder config.Folder) error {
	path, err := folder.CrashPath()
	if err != nil {
		return err
	}
	file, err := config.OpenForAppending(path)
	if err != nil {
		return err
	}
	return errors.Join(recordCrashes(file), file.Close())
}

func openLogFile(folder config.Folder) (*config.LogFile, error) {
	path, err := folder.LogPath()
	if err != nil {
		return nil, err
	}
	return config.OpenLog(path)
}

func newLogger(output io.Writer, options *slog.HandlerOptions) *slog.Logger {
	return slog.New(quietlog.New(slog.NewTextHandler(output, options)))
}
