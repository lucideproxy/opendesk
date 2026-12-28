package platform

import (
	"log/slog"
	"os"

	autostartwindows "github.com/lucideproxy/opendesk/host/internal/autostart/windows"
	displaywindows "github.com/lucideproxy/opendesk/host/internal/display/windows"
)

type native struct{ startedAtLogin bool }

func New() Platform {
	if err := displaywindows.UsePhysicalPixels(); err != nil {
		slog.Warn("the picture may be scaled", "error", err)
	}
	return native{startedAtLogin: autostartwindows.StartedAtLogin(os.Args[1:])}
}

func (native) Name() string { return "windows" }
