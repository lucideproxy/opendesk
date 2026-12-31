package platform

import (
	"errors"

	"github.com/lucideproxy/opendesk/host/internal/autostart"
	"github.com/lucideproxy/opendesk/host/internal/cursor"
	"github.com/lucideproxy/opendesk/host/internal/display"
	"github.com/lucideproxy/opendesk/host/internal/input"
	"github.com/lucideproxy/opendesk/host/internal/keystore"
	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/tray"
)

type native struct{}

func New() Platform { return native{} }

func (native) Name() string { return "linux" }

func (native) ScreenSource() (media.Source, error) { return nil, errors.ErrUnsupported }

func (native) PatternSource() (media.Source, error) { return nil, errors.ErrUnsupported }

func (native) Cursor() (cursor.Watcher, error) { return nil, errors.ErrUnsupported }

func (native) Injector() (input.Injector, error) { return nil, errors.ErrUnsupported }

func (native) Keystore() (keystore.Store, error) { return nil, errors.ErrUnsupported }

func (native) Tray() (tray.Tray, error) { return nil, errors.ErrUnsupported }

func (native) Autostart() (autostart.Setting, error) { return nil, errors.ErrUnsupported }

func (native) DisplayFitter(string) (display.Fitter, error) {
	return display.Fitter{}, errors.ErrUnsupported
}
