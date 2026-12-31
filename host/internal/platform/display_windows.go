package platform

import (
	"log/slog"

	"github.com/lucideproxy/opendesk/host/internal/display"
	"github.com/lucideproxy/opendesk/host/internal/display/matching"
	displaywindows "github.com/lucideproxy/opendesk/host/internal/display/windows"
)

func (native) DisplayFitter(recordPath string) (display.Fitter, error) {
	matcher := matching.New(displaywindows.Screens{}, recordPath, slog.Default())
	return display.Fitter{
		Open: matcher.Open, Recover: matcher.Recover, NeedsSize: true, OnByDefault: true,
		Unavailable: matching.ErrUnavailable,
	}, nil
}
