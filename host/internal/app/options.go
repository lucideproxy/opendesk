package app

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"

	"github.com/lucideproxy/opendesk/host/internal/config"
	"github.com/lucideproxy/opendesk/host/internal/protocol"
)

const (
	fallbackName  = "My computer"
	maxNameLength = 64
)

type SourceKind string

const (
	SourceScreen  SourceKind = "screen"
	SourcePattern SourceKind = "pattern"
)

type InputKind string

const (
	InputNative InputKind = "native"
	InputLog    InputKind = "log"
	InputNone   InputKind = "none"
)

var (
	ErrNoServer    = errors.New("no server is set, run dididesk-host pair --server https://your-server once")
	ErrServerInUse = errors.New("remove everyone's access before changing the server")
	ErrStarting    = errors.New("Dididesk can't read its saved pairing yet, try again in a moment")
	ErrBusy        = errors.New("the host is busy, try again")
	ErrOtherServer = errors.New("this computer is paired with another server, run dididesk-host reset first")
	ErrName        = errors.New("the name must have 1 to 64 characters and no control characters")
)

type Options struct {
	Folder       config.Folder
	Server       string
	Name         string
	Source       SourceKind
	Input        InputKind
	Headless     bool
	MenuOnly     bool
	StartAtLogin bool
	Output       io.Writer
	Log          *slog.Logger
}

func DefaultFolder() (string, error) {
	if runtime.GOOS != "darwin" {
		base, err := os.UserConfigDir()
		if err != nil {
			return "", fmt.Errorf("find the config folder: %w", err)
		}
		return filepath.Join(base, "Dididesk"), nil
	}
	home, err := config.AccountHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "Application Support", "Dididesk"), nil
}

func CheckName(name string) error {
	if !protocol.IsMachineName(name) {
		return ErrName
	}
	return nil
}

func DefaultName() string {
	host, err := os.Hostname()
	if err != nil {
		return fallbackName
	}
	return nameFromHost(host)
}

func nameFromHost(host string) string {
	printable := strings.Map(func(character rune) rune {
		if unicode.IsControl(character) || character == unicode.ReplacementChar {
			return -1
		}
		return character
	}, strings.TrimSuffix(host, ".local"))
	characters := []rune(strings.TrimSpace(printable))
	name := strings.TrimSpace(string(characters[:min(len(characters), maxNameLength)]))
	if !protocol.IsMachineName(name) {
		return fallbackName
	}
	return name
}
