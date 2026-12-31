package app

import (
	"context"
	"errors"
	"fmt"
	"time"
)

const monitorRemovalPatience = 5 * time.Second

func (h *Host) keepMonitor(lifetime context.Context) (stop func()) {
	parent := context.Background()
	if h.equipment.fitter.NeedsSize {
		parent = lifetime
	}
	ctx, cancel := context.WithCancel(parent)
	removed := make(chan struct{})
	go func() {
		defer close(removed)
		h.monitor.Run(ctx)
	}()
	return func() {
		cancel()
		select {
		case <-removed:
		case <-time.After(monitorRemovalPatience):
			h.options.Log.Warn("not waiting for the screen to get its own size back")
		}
	}
}

func (h *Host) findVirtualMonitor() {
	if err := h.equipment.fitterErr; err != nil {
		if h.options.MatchDisplay || !errors.Is(err, errors.ErrUnsupported) {
			h.showMonitorProblem(fmt.Errorf("the shared screen can't match the viewer: %w", err))
		}
		return
	}
	enabled, err := h.vault.VirtualMonitor(h.options.MenuOnly && h.equipment.fitter.OnByDefault)
	h.useVirtualMonitor(enabled || h.options.MatchDisplay, err)
}

func (h *Host) setVirtualMonitor(enabled bool) {
	if h.equipment.fitterErr == nil {
		h.useVirtualMonitor(enabled, h.vault.SetVirtualMonitor(enabled))
	}
}

func (h *Host) useVirtualMonitor(enabled bool, storageFailure error) {
	h.monitor.SetEnabled(enabled)
	h.board.change(func(v *view) {
		v.canUseVirtualMonitor, v.virtualMonitor, v.problems[topicSettings] = true, enabled, storageFailure
	})
}

func (h *Host) showMonitorProblem(err error) { h.board.report(topicVirtualMonitor, err) }
