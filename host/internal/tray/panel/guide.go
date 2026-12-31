package panel

import (
	"cmp"
	"unicode"
	"unicode/utf8"

	"github.com/lucideproxy/opendesk/host/internal/tray"
)

type Views interface {
	Fill(home, settings Page)
	ShowHome(takeFocus bool)
	ShowSettings()
	Release()
}

type Guide struct {
	words Words
	views Views
	form  ServerForm

	staleOffer string
	launched   bool
	introduced bool
}

func NewGuide(words Words, shown Views) *Guide { return &Guide{words: words, views: shown} }

func (g *Guide) Launch(byLoginItem bool) {
	g.launched = true
	if !byLoginItem {
		g.introduced = true
		g.views.ShowHome(true)
	}
}

func (g *Guide) EditServer() {
	g.form.Editing = true
	g.views.ShowHome(true)
}

func (g *Guide) KeepServer() { g.form.Editing, g.form.Failure = false, "" }

func (g *Guide) Submit(state tray.State) bool {
	if g.form.Checking {
		return false
	}
	g.form.Checking, g.form.Failure, g.staleOffer = true, "", offerIn(state)
	return true
}

func (g *Guide) Answered(err error) {
	g.form.Checking = false
	if err != nil {
		g.staleOffer, g.form.Failure = "", sentence(err)
		return
	}
	g.KeepServer()
}

func (g *Guide) Review(state tray.State, missing Card) {
	if !state.CanChangeServer && !state.NeedsServer {
		g.KeepServer()
	}
	if offerIn(state) != g.staleOffer {
		g.staleOffer = ""
	} else {
		state.SignInURL, state.PairingCode = "", ""
	}
	g.views.Fill(HomePage(g.words, state, missing, g.form), SettingsPage(g.words, state))
	g.introduceSetup(state)
}

func (g *Guide) introduceSetup(state tray.State) {
	needed := state.NeedsServer || state.CanStartOver || state.SignInURL != ""
	if g.launched && !g.introduced && needed {
		g.introduced = true
		g.views.ShowHome(true)
	}
}

func offerIn(state tray.State) string { return cmp.Or(state.PairingCode, state.SignInURL) }

func sentence(err error) string {
	text := Printable(err.Error())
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
