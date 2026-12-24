package app

import (
	"context"
	"errors"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/pairing"
	"github.com/lucideproxy/opendesk/host/internal/protocol"
)

type pairingResult struct {
	machine *pairing.Machine
	err     error
}

type pairingJob struct {
	cancel context.CancelFunc
	done   chan pairingResult
}

func (h *Host) startPairing(ctx context.Context) error {
	if err := h.prepareVault(); err != nil {
		h.board.report(topicPairing, err)
		h.blocked = true
		h.retryLater()
		return err
	}
	h.blocked = false
	if h.server == "" {
		return ErrNoServer
	}
	h.board.change(func(v *view) { v.problems[topicStartup], v.problems[topicPairing] = nil, nil })
	ctx, cancel := context.WithCancel(ctx)
	job := &pairingJob{cancel: cancel, done: make(chan pairingResult, 1)}
	pairer := &pairing.Pairer{
		Vault: h.vault, Server: h.server, Name: h.name, Platform: protocol.Platform(h.system.Name()), Log: h.options.Log,
		OnCode: h.showPairingCode, OnProblem: h.showPairingProblem,
	}
	go func() {
		machine, err := pairer.Run(ctx)
		job.done <- pairingResult{machine: machine, err: err}
	}()
	h.job = job
	return nil
}

func (h *Host) prepareVault() error {
	if h.outdated {
		if err := h.vault.Forget(); err != nil {
			return err
		}
		h.outdated = false
	}
	if h.server == "" {
		return nil
	}
	return h.vault.SetPendingServer(h.server)
}

func (h *Host) stopPairing() {
	h.blocked = false
	if h.job == nil {
		return
	}
	h.job.cancel()
	result := <-h.job.done
	h.job = nil
	h.board.change(func(v *view) { v.pairingCode = "" })
	if result.machine != nil {
		h.adopt(result.machine)
	}
}

func (h *Host) finishPairing(result pairingResult) error {
	h.job.cancel()
	h.job = nil
	h.board.change(func(v *view) { v.pairingCode, v.problems[topicPairing] = "", result.err })
	if result.err != nil {
		if errors.Is(result.err, pairing.ErrKeystore) || errors.Is(result.err, pairing.ErrUnsaved) {
			h.blocked = true
			h.retryLater()
		}
		return result.err
	}
	h.adopt(result.machine)
	return nil
}

func (h *Host) adopt(machine *pairing.Machine) {
	h.outdated = false
	h.serve(machine)
	h.board.report(topicPairing, nil)
	h.enableStartAtLoginOnce()
}

func (h *Host) showPairingCode(code string, _ time.Time) {
	h.board.change(func(v *view) {
		v.pairingCode = code
		if !errors.Is(v.problems[topicPairing], pairing.ErrBadProof) {
			v.problems[topicPairing] = nil
		}
	})
}

func (h *Host) showPairingProblem(err error) {
	h.board.change(func(v *view) { v.pairingCode, v.problems[topicPairing] = "", err })
}
