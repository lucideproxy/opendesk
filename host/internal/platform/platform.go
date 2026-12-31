package platform

import (
	"context"

	"github.com/lucideproxy/opendesk/host/internal/autostart"
	"github.com/lucideproxy/opendesk/host/internal/cursor"
	"github.com/lucideproxy/opendesk/host/internal/display"
	"github.com/lucideproxy/opendesk/host/internal/gamepad"
	"github.com/lucideproxy/opendesk/host/internal/input"
	"github.com/lucideproxy/opendesk/host/internal/keystore"
	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/tray"
)

type Platform interface {
	Name() string
	ScreenSource() (media.Source, error)
	PatternSource() (media.Source, error)
	Cursor() (cursor.Watcher, error)
	Injector() (input.Injector, error)
	Gamepad(ctx context.Context, layout gamepad.Layout) (gamepad.Controller, error)
	Keystore() (keystore.Store, error)
	Tray() (tray.Tray, error)
	Autostart() (autostart.Setting, error)
	DisplayFitter(recordPath string) (display.Fitter, error)
}
