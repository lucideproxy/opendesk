//go:build darwin

package darwin

/*
#include "app.h"
#include "menu.h"
*/
import "C"

import (
	"context"
	"errors"
	"runtime"
	"runtime/cgo"
	"strings"
	"sync"

	"github.com/lucideproxy/opendesk/host/internal/tray"
	"github.com/lucideproxy/opendesk/host/internal/tray/panel"
)

func init() { runtime.LockOSThread() }

type surface interface {
	show()
	render(items []panel.Item, image icon)
	release()
}

type Tray struct {
	newSurface func(cgo.Handle) surface
	newWindows func(cgo.Handle) panel.Views
	prepare    func(cgo.Handle)
	access     func() access
	handle     cgo.Handle

	mu      sync.Mutex
	state   tray.State
	running bool

	effects panel.Effects
	surface surface
	guide   *panel.Guide
	answers chan error
}

var _ tray.Tray = (*Tray)(nil)

func New() *Tray {
	created := newTray(
		func(handle cgo.Handle) surface { return newMenuView(handle) },
		func(handle cgo.Handle) panel.Views { return newAppWindows(handle) },
	)
	created.prepare = becomeApp
	return created
}

func newTray(newSurface func(cgo.Handle) surface, newWindows func(cgo.Handle) panel.Views) *Tray {
	created := &Tray{
		newSurface: newSurface, newWindows: newWindows, prepare: func(cgo.Handle) {},
		access: systemAccess, effects: systemEffects(),
	}
	created.handle = cgo.NewHandle(created)
	return created
}

func (t *Tray) Run(ctx context.Context, actions tray.Actions) error {
	if !onMainThread() {
		return errors.New("the tray must run on the main thread")
	}
	if !t.setRunning(true) {
		return errors.New("the tray is already running")
	}
	defer t.setRunning(false)

	t.prepare(t.handle)
	shown := t.newWindows(t.handle)
	defer shown.Release()
	t.guide, t.answers = panel.NewGuide(words, shown), make(chan error, 1)
	t.effects.Actions = actions
	t.effects.EditServer, t.effects.KeepServer = t.guide.EditServer, t.guide.KeepServer
	t.effects.SubmitServer = t.submitServer
	t.effects.ShowHome, t.effects.ShowSettings = func() { shown.ShowHome(true) }, shown.ShowSettings
	t.surface = t.newSurface(t.handle)
	defer t.surface.release()
	t.surface.show()
	t.render()

	stop := context.AfterFunc(ctx, stopRunLoop)
	defer stop()
	runLoop()
	return nil
}

func (t *Tray) Update(state tray.State) {
	t.mu.Lock()
	t.state = state
	running := t.running
	t.mu.Unlock()
	if running {
		renderOnMainThread(t.handle)
	}
}

func (t *Tray) setRunning(running bool) (changed bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	changed = t.running != running
	t.running = running
	return changed
}

func (t *Tray) current() (tray.State, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.state, t.running
}

func (t *Tray) render() {
	state, running := t.current()
	if !running {
		return
	}
	select {
	case err := <-t.answers:
		t.guide.Answered(err)
	default:
	}
	missing := t.access().missing(state)
	t.surface.render(panel.Menu(state, missing), iconFor(panel.SignalFor(state, missing)))
	t.guide.Review(state, missing)
}

func (t *Tray) becameActive() {
	if check := t.effects.Actions.CheckStartAtLogin; check != nil {
		check()
	}
	t.render()
}

func (t *Tray) submitServer(address string) {
	state, running := t.current()
	set, answers := t.effects.Actions.SetServer, t.answers
	if !running || set == nil || !t.guide.Submit(state) {
		return
	}
	go func() {
		answers <- set(strings.TrimSpace(address))
		renderOnMainThread(t.handle)
	}()
}

//export trayRender
func trayRender(handle C.uintptr_t) {
	cgo.Handle(handle).Value().(*Tray).render()
}

//export trayBecameActive
func trayBecameActive(handle C.uintptr_t) {
	cgo.Handle(handle).Value().(*Tray).becameActive()
}

//export trayItemChosen
func trayItemChosen(handle C.uintptr_t, chosen C.int, payload *C.char) {
	target := cgo.Handle(handle).Value().(*Tray)
	state, _ := target.current()
	target.effects.Perform(panel.Command(chosen), C.GoString(payload), state)
	renderOnMainThread(target.handle)
}

//export trayLaunched
func trayLaunched(handle C.uintptr_t, byLoginItem C.bool) {
	target := cgo.Handle(handle).Value().(*Tray)
	target.guide.Launch(bool(byLoginItem))
	target.render()
}

//export trayTerminating
func trayTerminating(handle C.uintptr_t) {
	target := cgo.Handle(handle).Value().(*Tray)
	if stop := target.effects.Actions.Stop; stop != nil {
		stop()
	}
}
