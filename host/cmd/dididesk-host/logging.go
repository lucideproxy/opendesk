package main

import (
	"io"
	"log/slog"
	"os"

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
	return newLogger(io.MultiWriter(file, os.Stderr), level), file.Close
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
