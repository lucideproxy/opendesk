package app

import (
	"errors"

	"github.com/lucideproxy/opendesk/host/internal/app/rehearsal"
	"github.com/lucideproxy/opendesk/host/internal/cursor"
	"github.com/lucideproxy/opendesk/host/internal/display"
	"github.com/lucideproxy/opendesk/host/internal/gamepad"
	"github.com/lucideproxy/opendesk/host/internal/input"
	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/platform"
)

type equipment struct {
	openSource   func() (media.Source, error)
	openCursor   func() (cursor.Watcher, error)
	openInjector func() (input.Injector, error)
	fitter       display.Fitter
	fitterErr    error

	openGamepad gamepad.Opener
}

func chooseEquipment(options Options, system platform.Platform) equipment {
	stage := rehearsal.NewStage()
	chosen := equipment{openSource: system.ScreenSource, openCursor: system.Cursor, fitterErr: errors.ErrUnsupported}
	if options.Source == SourcePattern {
		chosen.openSource = system.PatternSource
		chosen.openCursor = func() (cursor.Watcher, error) { return stage.Cursor(), nil }
	} else {
		chosen.fitter, chosen.fitterErr = system.DisplayFitter(options.Folder.DisplayRecordPath())
	}
	switch options.Input {
	case InputNative:
		chosen.openInjector, chosen.openGamepad = system.Injector, system.Gamepad
	case InputLog:
		chosen.openInjector = func() (input.Injector, error) {
			injector, err := stage.Injector(options.Folder.InputLogPath())
			if err != nil {
				return nil, err
			}
			return injector, nil
		}
	case InputNone:
	}
	return chosen
}
