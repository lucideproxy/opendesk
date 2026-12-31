package platform

import (
	"context"
	"errors"

	"github.com/lucideproxy/opendesk/host/internal/autostart"
	"github.com/lucideproxy/opendesk/host/internal/config"
	"github.com/lucideproxy/opendesk/host/internal/cursor"
	cursorlinux "github.com/lucideproxy/opendesk/host/internal/cursor/linux"
	"github.com/lucideproxy/opendesk/host/internal/display"
	"github.com/lucideproxy/opendesk/host/internal/gamepad"
	"github.com/lucideproxy/opendesk/host/internal/input"
	inputlinux "github.com/lucideproxy/opendesk/host/internal/input/linux"
	"github.com/lucideproxy/opendesk/host/internal/keystore"
	keystorelinux "github.com/lucideproxy/opendesk/host/internal/keystore/linux"
	"github.com/lucideproxy/opendesk/host/internal/media"
	medialinux "github.com/lucideproxy/opendesk/host/internal/media/linux"
	"github.com/lucideproxy/opendesk/host/internal/tray"
	"github.com/lucideproxy/opendesk/host/internal/x11"
)

type native struct{}

func New() Platform { return native{} }

func (native) Name() string { return "linux" }

func (native) ScreenSource() (media.Source, error) {
	if _, err := x11.Name(); err != nil {
		return nil, err
	}
	return medialinux.NewScreenSource(), nil
}

func (native) PatternSource() (media.Source, error) { return medialinux.NewPatternSource(), nil }

func (native) Cursor() (cursor.Watcher, error) {
	if _, err := x11.Name(); err != nil {
		return nil, errors.Join(cursor.ErrUnavailable, err)
	}
	return cursorlinux.Watcher{}, nil
}

func (native) Injector() (input.Injector, error) { return inputlinux.New() }

func (native) Keystore() (keystore.Store, error) {
	account, err := config.AccountData()
	if err != nil {
		return nil, err
	}
	return keystorelinux.New(account), nil
}

func (native) Gamepad(context.Context, gamepad.Layout) (gamepad.Controller, error) {
	return nil, errors.ErrUnsupported
}

func (native) Tray() (tray.Tray, error) { return nil, errors.ErrUnsupported }

func (native) Autostart() (autostart.Setting, error) { return nil, errors.ErrUnsupported }

func (native) DisplayFitter(string) (display.Fitter, error) {
	return display.Fitter{}, errors.ErrUnsupported
}
