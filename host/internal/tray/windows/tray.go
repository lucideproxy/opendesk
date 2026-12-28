//go:build windows

package windows

import (
	"context"
	"errors"
	"image"
	"runtime"
	"strings"
	"sync"

	"github.com/lucideproxy/opendesk/host/internal/tray"
	"github.com/lucideproxy/opendesk/host/internal/tray/panel"
)

type choice struct {
	command panel.Command
	payload string
}

type Tray struct {
	startedAtLogin bool

	mu            sync.Mutex
	state         tray.State
	window        uintptr
	renderWaiting bool

	loop    loop
	views   *views
	status  *statusIcon
	guide   *panel.Guide
	effects panel.Effects
	choices []choice
	answers chan error
}

var _ tray.Tray = (*Tray)(nil)

func New(startedAtLogin bool) *Tray {
	return &Tray{
		startedAtLogin: startedAtLogin, answers: make(chan error, 1),
		effects: panel.Effects{Words: words, OpenURL: openLink},
	}
}

func (t *Tray) Run(ctx context.Context, actions tray.Actions) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := t.open(actions); err != nil {
		return err
	}
	defer t.close()

	stop := context.AfterFunc(ctx, func() { t.post(stopMessage) })
	defer stop()
	t.render()
	t.guide.Launch(t.startedAtLogin)
	t.render()
	t.loop.run(func() bool { return true })
	return t.loop.failure
}

func (t *Tray) Update(state tray.State) {
	t.mu.Lock()
	t.state = state
	t.mu.Unlock()
	t.askToRender()
}

func (t *Tray) askToRender() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.window != 0 && !t.renderWaiting {
		t.renderWaiting = call(postMessage, t.window, renderMessage, 0, 0) != 0
	}
}

func (t *Tray) renderAsked() {
	t.mu.Lock()
	t.renderWaiting = false
	t.mu.Unlock()
	t.render()
}

func (t *Tray) current() (state tray.State, window uintptr) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.state, t.window
}

func (t *Tray) setWindow(window uintptr) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.window, t.renderWaiting = window, false
}

func (t *Tray) open(actions tray.Actions) error {
	if _, window := t.current(); window != 0 {
		return errors.New("the tray is already running")
	}
	allowDarkMenus()
	window, err := newHostWindow()
	if err != nil {
		return err
	}
	shown, err := newViews(&t.loop, t.choose)
	if err != nil {
		call(destroyWindow, window)
		return err
	}
	t.loop, t.choices = loop{}, nil
	t.views, t.status = shown, newStatusIcon(window, shown.appearance)
	t.guide = panel.NewGuide(words, shown)
	t.effects.Actions = actions
	t.effects.Copy = func(text string) { copyText(window, text) }
	t.effects.Confirm = shown.ask
	t.effects.EditServer, t.effects.KeepServer = t.guide.EditServer, t.guide.KeepServer
	t.effects.SubmitServer = t.submitServer
	t.effects.ShowHome, t.effects.ShowSettings = func() { shown.ShowHome(true) }, shown.ShowSettings
	receivers.Store(window, t)
	t.setWindow(window)
	return nil
}

func (t *Tray) close() {
	_, window := t.current()
	t.setWindow(0)
	t.status.remove()
	t.views.Release()
	call(destroyWindow, window)
}

func (t *Tray) render() {
	select {
	case err := <-t.answers:
		t.guide.Answered(err)
	default:
	}
	state, _ := t.current()
	t.status.show(panel.SignalFor(state, nil))
	t.guide.Review(state, nil)
}

func (t *Tray) choose(command panel.Command, payload string) {
	t.choices = append(t.choices, choice{command, payload})
	t.post(choiceMessage)
}

func (t *Tray) performChoices() {
	for len(t.choices) > 0 {
		next := t.choices[0]
		t.choices = t.choices[1:]
		state, _ := t.current()
		t.effects.Perform(next.command, next.payload, state)
	}
	t.render()
}

func (t *Tray) submitServer(address string) {
	state, _ := t.current()
	set := t.effects.Actions.SetServer
	if set == nil || !t.guide.Submit(state) {
		return
	}
	go func() {
		t.answers <- set(strings.TrimSpace(address))
		t.askToRender()
	}()
}

func (t *Tray) openMenu(at image.Point) {
	state, window := t.current()
	items := panel.Menu(state, nil)
	if chosen, picked := pickFromMenu(window, items, at); picked {
		t.choose(chosen, "")
	} else {
		t.status.focus()
	}
}

func (t *Tray) stop() {
	if stop := t.effects.Actions.Stop; stop != nil {
		stop()
	}
}
