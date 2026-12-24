package app

import (
	"context"

	"github.com/lucideproxy/opendesk/host/internal/config"
)

func (h *Host) setServer(address string) error {
	server, err := config.ParseTypedServer(address)
	if err != nil {
		return err
	}
	if err := h.board.canChangeServer(); err != nil {
		return err
	}
	if !h.queue(func(ctx context.Context) error { return h.changeServer(ctx, server) }) {
		return ErrBusy
	}
	return nil
}

func (h *Host) changeServer(ctx context.Context, server string) error {
	h.stopPairing()
	if h.machine != nil {
		h.options.Log.Warn("kept the server because this computer was paired in the meantime")
		return nil
	}
	h.server = server
	h.showServer()
	return h.startPairing(ctx)
}

func (h *Host) showServer() {
	h.board.change(func(v *view) { v.server = h.server })
}
