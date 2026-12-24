//go:build darwin

package darwin

import (
	"unicode"
	"unicode/utf8"

	"github.com/lucideproxy/opendesk/host/internal/tray"
)

type windows interface {
	fill(home, settings page)
	showHome(takeFocus bool)
	showSettings()
	release()
}

type guide struct {
	windows windows
	form    serverForm

	staleCode  string
	launched   bool
	introduced bool
}

func newGuide(shown windows) *guide { return &guide{windows: shown} }

func (g *guide) launch(byLoginItem bool) {
	g.launched = true
	if !byLoginItem {
		g.introduced = true
		g.windows.showHome(true)
	}
}

func (g *guide) editServer() {
	g.form.editing = true
	g.windows.showHome(true)
}

func (g *guide) keepServer() { g.form.editing, g.form.failure = false, "" }

func (g *guide) submit(state tray.State) bool {
	if g.form.checking {
		return false
	}
	g.form.checking, g.form.failure, g.staleCode = true, "", state.PairingCode
	return true
}

func (g *guide) answered(err error) {
	g.form.checking = false
	if err != nil {
		g.staleCode, g.form.failure = "", sentence(err)
		return
	}
	g.keepServer()
}

func (g *guide) review(state tray.State, granted access) {
	if !state.CanChangeServer && !state.NeedsServer {
		g.keepServer()
	}
	if state.PairingCode != g.staleCode {
		g.staleCode = ""
	} else {
		state.PairingCode = ""
	}
	g.windows.fill(homePage(state, granted, g.form), settingsPage(state))
	g.introduceSetup(state)
}

func (g *guide) introduceSetup(state tray.State) {
	needed := state.NeedsServer || state.CanStartOver || state.PairingCode != ""
	if g.launched && !g.introduced && needed {
		g.introduced = true
		g.windows.showHome(true)
	}
}

func sentence(err error) string {
	text := printable(err.Error())
	first, size := utf8.DecodeRuneInString(text)
	if size == 0 {
		return "That address didn't work."
	}
	text = string(unicode.ToUpper(first)) + text[size:]
	if last, _ := utf8.DecodeLastRuneInString(text); unicode.IsPunct(last) {
		return text
	}
	return text + "."
}
