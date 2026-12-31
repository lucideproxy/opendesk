package app

import (
	"context"
	"errors"

	"github.com/lucideproxy/opendesk/host/internal/audio"
	"github.com/lucideproxy/opendesk/host/internal/formfactor"
	"github.com/lucideproxy/opendesk/host/internal/input"
	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/pairing"
	"github.com/lucideproxy/opendesk/host/internal/protocol"
	"github.com/lucideproxy/opendesk/host/internal/session"
	"github.com/lucideproxy/opendesk/host/internal/signaling"
)

type connection struct {
	manager *session.Manager
	sound   *session.SharedSound
	ended   chan error
	stop    func()
}

func (h *Host) connect(machine *pairing.Machine) {
	opened := &connection{ended: make(chan error, 1), sound: h.sound.current()}
	var client *signaling.Client
	opened.manager = session.NewManager(session.Config{
		Authority: session.Authority{MachineID: machine.ID, Key: machine.Key, Access: machine.Access},
		Log:       h.options.Log, Send: func(message protocol.Message) error { return client.Send(message) },
		OpenSource: h.equipment.openSource, OpenCursor: h.equipment.openCursor, OpenInjector: h.equipment.openInjector,
		OpenGamepad: h.equipment.openGamepad,
		Monitor:     h.monitor, TuneNetwork: h.tuneNetwork,
		Sound:    opened.sound,
		OnViewer: h.showViewer, OnAccess: h.noteAccess, OnProblem: h.showSessionProblem,
	})
	client = signaling.New(signaling.Config{
		Server: machine.Server, MachineID: machine.ID, Key: machine.Key, Timing: signaling.DefaultTiming,
		FormFactor: formfactor.Detect(),
		Log:        h.options.Log, Handle: opened.manager.Handle, OnOnline: h.showOnline, OnOffline: h.showOffline,
	})
	managing, stopManaging := context.WithCancel(context.Background())
	signalling, stopSignalling := context.WithCancel(context.Background())
	managed, signalled := make(chan struct{}), make(chan struct{})
	opened.stop = func() {
		stopManaging()
		<-managed
		stopSignalling()
		<-signalled
	}
	h.connection.Store(opened)
	go func() {
		defer close(managed)
		opened.manager.Run(managing)
	}()
	go func() {
		defer close(signalled)
		if err := client.Run(signalling); err != nil {
			opened.ended <- err
		}
	}()
}

func (h *Host) showViewer(name string) {
	h.board.change(func(v *view) { v.connected, v.viewerName = name != "", name })
	if h.upkeep != nil {
		h.upkeep.UseChanged()
	}
}

func (h *Host) showOnline() {
	h.board.change(func(v *view) { v.online, v.problems[topicSignaling] = true, nil })
}

func (h *Host) showOffline(err error) {
	h.board.change(func(v *view) {
		v.online, v.problems[topicSignaling] = false, nil
		for _, explained := range []error{
			signaling.ErrUnauthorized, signaling.ErrUnknownMachine, signaling.ErrReplaced,
		} {
			if errors.Is(err, explained) {
				v.problems[topicSignaling] = explained
			}
		}
	})
}

func (h *Host) noteAccess(err error) {
	h.board.report(topicAccess, err)
	select {
	case h.accessChanged <- struct{}{}:
	default:
	}
}

func (h *Host) showSessionProblem(problem session.Problem, err error) {
	for _, explained := range []error{media.ErrPermission, input.ErrPermission, audio.ErrPermission} {
		if errors.Is(err, explained) {
			err = nil
		}
	}
	switch problem {
	case session.ProblemScreen:
		h.board.report(topicScreen, err)
	case session.ProblemInput:
		h.board.report(topicInput, err)
	case session.ProblemSound:
		h.showSoundProblem(err)
	}
}
