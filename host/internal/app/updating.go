package app

import (
	"context"

	"github.com/lucideproxy/opendesk/host/internal/app/upkeep"
	"github.com/lucideproxy/opendesk/host/internal/tray"
	"github.com/lucideproxy/opendesk/host/internal/updates"
)

type updateSource struct {
	enabled func() bool
	confirm func() bool
	check   func(ctx context.Context, current string) (upkeep.Release, error)
	install func(ctx context.Context, path string) error
}

type installation struct {
	path string
	done chan error
}

func officialUpdates() updateSource {
	return updateSource{enabled: updates.Enabled, confirm: updates.RequiresConfirmation, check: checkOfficialUpdates, install: updates.Install}
}

func checkOfficialUpdates(ctx context.Context, current string) (upkeep.Release, error) {
	release, err := updates.Check(ctx, current)
	return upkeep.Release{Version: release.Version, Download: release.Download}, err
}

func (h *Host) offerUpdates(quit func()) {
	if !h.options.MenuOnly || h.options.Headless || !h.updates.enabled() {
		return
	}
	h.upkeep = upkeep.New(upkeep.Config{
		ConfirmInstall: h.updates.confirm != nil && h.updates.confirm(),
		Version:        h.options.Version, Folder: h.options.Folder, Log: h.options.Log,
		Check: h.updates.check, Install: h.handOverUpdate, InUse: h.board.isConnected, Show: h.showUpdate, Quit: quit,
	})
}

func (h *Host) keepUpdated(ctx context.Context) (stop func()) {
	if h.upkeep == nil {
		return func() {}
	}
	ctx, cancel := context.WithCancel(ctx)
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		h.upkeep.Run(ctx)
	}()
	return func() {
		cancel()
		<-stopped
	}
}

func (h *Host) showUpdate(update tray.Update, problem error) {
	h.board.change(func(v *view) { v.update, v.updateProblem = update, problem })
}

func (h *Host) handOverUpdate(ctx context.Context, path string) error {
	asked := installation{path: path, done: make(chan error, 1)}
	select {
	case h.installations <- asked:
		return <-asked.done
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (h *Host) installUpdate(ctx context.Context, path string) error {
	if h.board.isConnected() {
		return upkeep.ErrInUse
	}
	current := h.connection.Load()
	if current != nil && !current.manager.StopIfIdle() {
		return upkeep.ErrInUse
	}
	h.disconnectForGood()
	err := h.updates.install(ctx, path)
	if err != nil && current != nil {
		h.connect(h.machine)
	}
	return err
}
