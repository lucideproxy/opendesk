//go:build darwin

package darwin

import (
	"errors"
	"slices"
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/tray"
)

type recordingWindows struct {
	calls []string
	home  page
}

func (w *recordingWindows) record(call string) { w.calls = append(w.calls, call) }

func (w *recordingWindows) fill(home, _ page) { w.home = home }

func (w *recordingWindows) showHome(takeFocus bool) {
	if takeFocus {
		w.record("show home")
		return
	}
	w.record("show home quietly")
}

func (w *recordingWindows) showSettings() { w.record("show settings") }

func (w *recordingWindows) release() { w.record("release") }

func (w *recordingWindows) expect(t *testing.T, want ...string) {
	t.Helper()
	if !slices.Equal(w.calls, want) {
		t.Errorf("window calls %q, want %q", w.calls, want)
	}
	w.calls = nil
}

func newRecordedGuide() (*guide, *recordingWindows) {
	shown := &recordingWindows{}
	return newGuide(shown), shown
}

func unpaired(code string) tray.State {
	return tray.State{Server: server, CanChangeServer: true, PairingCode: code}
}

func paired(status tray.Status) tray.State {
	return tray.State{Status: status, Server: server}
}

func TestOpeningTheAppShowsItsWindowOnce(t *testing.T) {
	g, shown := newRecordedGuide()
	g.review(unpaired(""), allGranted)
	shown.expect(t)
	g.launch(false)
	shown.expect(t, "show home")
	g.review(unpaired("ONE"), allGranted)
	g.review(unpaired("TWO"), allGranted)
	g.review(paired(tray.StatusReady), allGranted)
	shown.expect(t)
}

func TestStartingAtLoginStaysOutOfTheWayUnlessSetupIsNeeded(t *testing.T) {
	g, shown := newRecordedGuide()
	g.launch(true)
	g.review(tray.State{}, allGranted)
	g.review(paired(tray.StatusReady), allGranted)
	g.review(paired(tray.StatusConnected), allGranted)
	shown.expect(t)

	for _, state := range []tray.State{{NeedsServer: true}, {CanStartOver: true}, unpaired("ONE")} {
		g, shown = newRecordedGuide()
		g.launch(true)
		g.review(state, allGranted)
		g.review(state, allGranted)
		shown.expect(t, "show home")
	}
}

func TestAnAcceptedAddressHidesTheOldCodeUntilTheNewOne(t *testing.T) {
	g, shown := newRecordedGuide()
	g.editServer()
	shown.expect(t, "show home")
	if !g.submit(unpaired("OLD")) || g.submit(unpaired("OLD")) {
		t.Fatal("an address can be sent once at a time")
	}
	g.answered(nil)
	g.review(unpaired("OLD"), allGranted)
	if texts := textsOf(shown.home); slices.Contains(texts, "OLD") || !slices.Contains(texts, "Getting a pairing code…") {
		t.Errorf("page %q", texts)
	}
	g.review(unpaired("NEW"), allGranted)
	if texts := textsOf(shown.home); !slices.Contains(texts, "NEW") {
		t.Errorf("page %q", texts)
	}
}

func TestARefusedAddressCanBeCorrected(t *testing.T) {
	g, shown := newRecordedGuide()
	state := unpaired("ONE")
	g.editServer()
	g.submit(state)
	g.review(state, allGranted)
	if !slices.Contains(textsOf(shown.home), "Connecting…") {
		t.Errorf("page %q", textsOf(shown.home))
	}
	g.answered(errors.New("plain http works only for this computer"))
	g.review(state, allGranted)
	if !slices.Contains(textsOf(shown.home), "Plain http works only for this computer.") {
		t.Errorf("page %q", textsOf(shown.home))
	}
	g.keepServer()
	g.review(state, allGranted)
	if texts := textsOf(shown.home); !slices.Contains(texts, "ONE") {
		t.Errorf("page %q", texts)
	}
	if !g.submit(state) {
		t.Error("cannot try again")
	}
}

func TestTheServerFormClosesWhenTheServerCanNoLongerChange(t *testing.T) {
	g, shown := newRecordedGuide()
	g.editServer()
	g.review(paired(tray.StatusReady), allGranted)
	if len(blocksOf(shown.home)) != 0 {
		t.Errorf("page %+v", shown.home)
	}
}
