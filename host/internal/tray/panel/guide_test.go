package panel_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/tray"
	"github.com/lucideproxy/opendesk/host/internal/tray/panel"
	"github.com/lucideproxy/opendesk/host/internal/tray/panel/paneltest"
)

func newRecordedGuide() (*panel.Guide, *paneltest.Views) {
	shown := &paneltest.Views{}
	return panel.NewGuide(words, shown), shown
}

func unpaired(code string) tray.State {
	return tray.State{Server: server, CanChangeServer: true, SignInURL: code}
}

func paired(status tray.Status) tray.State {
	return tray.State{Status: status, Server: server}
}

func TestOpeningTheAppShowsItsWindowOnce(t *testing.T) {
	g, shown := newRecordedGuide()
	g.Review(unpaired(""), nil)
	shown.Expect(t)
	g.Launch(false)
	shown.Expect(t, "show home")
	g.Review(unpaired("ONE"), nil)
	g.Review(unpaired("TWO"), nil)
	g.Review(paired(tray.StatusReady), nil)
	shown.Expect(t)
}

func TestStartingAtLoginStaysOutOfTheWayUnlessSetupIsNeeded(t *testing.T) {
	g, shown := newRecordedGuide()
	g.Launch(true)
	g.Review(tray.State{}, nil)
	g.Review(paired(tray.StatusReady), nil)
	g.Review(paired(tray.StatusConnected), nil)
	shown.Expect(t)

	for _, state := range []tray.State{{NeedsServer: true}, {CanStartOver: true}, unpaired("ONE")} {
		g, shown = newRecordedGuide()
		g.Launch(true)
		g.Review(state, nil)
		g.Review(state, nil)
		shown.Expect(t, "show home")
	}
}

func TestAnAcceptedAddressHidesTheOldCodeUntilTheNewOne(t *testing.T) {
	g, shown := newRecordedGuide()
	g.EditServer()
	shown.Expect(t, "show home")
	if !g.Submit(unpaired("OLD")) || g.Submit(unpaired("OLD")) {
		t.Fatal("an address can be sent once at a time")
	}
	g.Answered(nil)
	g.Review(unpaired("OLD"), nil)
	if texts := paneltest.Texts(shown.Home); slices.Contains(texts, "OLD") || !slices.Contains(texts, "Preparing sign-in…") {
		t.Errorf("page %q", texts)
	}
	g.Review(unpaired("NEW"), nil)
	if texts := paneltest.Texts(shown.Home); buttonTitled(t, shown.Home, "Sign In").Payload != "NEW" {
		t.Errorf("page %q", texts)
	}
}

func TestAnAcceptedAddressHidesACodeForTheOldServer(t *testing.T) {
	g, shown := newRecordedGuide()
	state := tray.State{Server: server, CanChangeServer: true, PairingWithApp: true, PairingCode: "OLD"}
	g.EditServer()
	g.Submit(state)
	g.Answered(nil)
	g.Review(state, nil)
	if texts := paneltest.Texts(shown.Home); slices.Contains(texts, "OLD") {
		t.Errorf("page %q", texts)
	}
	state.PairingCode = "NEW"
	g.Review(state, nil)
	if texts := paneltest.Texts(shown.Home); !slices.Contains(texts, "NEW") {
		t.Errorf("page %q", texts)
	}
}

func TestARefusedAddressCanBeCorrected(t *testing.T) {
	g, shown := newRecordedGuide()
	state := unpaired("ONE")
	g.EditServer()
	g.Submit(state)
	g.Review(state, nil)
	if !slices.Contains(paneltest.Texts(shown.Home), "Connecting…") {
		t.Errorf("page %q", paneltest.Texts(shown.Home))
	}
	g.Answered(errors.New("plain http works only for this computer"))
	g.Review(state, nil)
	if !slices.Contains(paneltest.Texts(shown.Home), "Plain http works only for this computer.") {
		t.Errorf("page %q", paneltest.Texts(shown.Home))
	}
	g.KeepServer()
	g.Review(state, nil)
	if texts := paneltest.Texts(shown.Home); buttonTitled(t, shown.Home, "Sign In").Payload != "ONE" {
		t.Errorf("page %q", texts)
	}
	if !g.Submit(state) {
		t.Error("cannot try again")
	}
}

func TestTheServerFormClosesWhenTheServerCanNoLongerChange(t *testing.T) {
	g, shown := newRecordedGuide()
	g.EditServer()
	g.Review(paired(tray.StatusReady), nil)
	if len(paneltest.Blocks(shown.Home)) != 0 {
		t.Errorf("page %+v", shown.Home)
	}
}
