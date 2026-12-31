package app

import (
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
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

type SoundKind string

const (
	SoundAsSaved SoundKind = ""
	SoundOff     SoundKind = "off"
	SoundSystem  SoundKind = "system"
	SoundTone    SoundKind = "tone"
)

var (
	ErrNoServer    = errors.New("no server is set, run opendesk-host pair --server https://your-server once")
	ErrServerInUse = errors.New("unpair this computer before changing the server")
	ErrStarting    = errors.New("OpenDesk can't read its saved pairing yet, try again in a moment")
	ErrBusy        = errors.New("the host is busy, try again")
	ErrOtherServer = errors.New("this computer is paired with another server, run opendesk-host reset first")
	ErrName        = errors.New("the name must have 1 to 64 characters and no control characters")
)

type Options struct {
	Version      string
	Folder       config.Folder
	Server       string
	Name         string
	Source       SourceKind
	Input        InputKind
	Sound        SoundKind
	Headless     bool
	MenuOnly     bool
	StartAtLogin bool
	MatchDisplay bool
	Output       io.Writer
	Log          *slog.Logger
}

func DefaultFolder() (string, error) {
	data, err := config.AccountData()
	if err != nil {
		return "", err
	}
	return filepath.Join(data, "OpenDesk"), nil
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
