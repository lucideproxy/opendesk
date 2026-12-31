package session

import (
	"log/slog"

	"github.com/pion/webrtc/v4"

	"github.com/lucideproxy/opendesk/host/internal/audio"
	"github.com/lucideproxy/opendesk/host/internal/cursor"
	"github.com/lucideproxy/opendesk/host/internal/display"
	"github.com/lucideproxy/opendesk/host/internal/gamepad"
	"github.com/lucideproxy/opendesk/host/internal/input"
	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/protocol"
)

type Problem int

const (
	ProblemScreen Problem = iota
	ProblemInput
	ProblemSound
)

type Config struct {
	Authority    Authority
	Log          *slog.Logger
	Send         func(protocol.Message) error
	OpenSource   func() (media.Source, error)
	OpenInjector func() (input.Injector, error)
	OpenCursor   func() (cursor.Watcher, error)
	OpenGamepad  gamepad.Opener
	Sound        audio.Source
	Monitor      *display.Keeper
	OnViewer     func(name string)
	OnAccess     func(error)
	OnProblem    func(problem Problem, err error)
	TuneNetwork  func(*webrtc.SettingEngine)
}
