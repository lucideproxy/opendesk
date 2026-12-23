//go:build darwin

package darwin

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/tray"
)

var allGranted = access{screenRecording: true, accessibility: true}

func titles(items []item) []string {
	var all []string
	for _, entry := range items {
		all = append(all, entry.title)
	}
	return all
}

func TestTheMenuIsShort(t *testing.T) {
	always := []item{
		{separator: true},
		{title: "Open Dididesk", command: commandShowHome},
		{title: "Settings…", command: commandShowSettings},
		{separator: true},
		{title: "Quit Dididesk", command: commandQuit},
	}
	for _, test := range []struct {
		state tray.State
		want  []item
	}{
		{tray.State{Status: tray.StatusReady, MachineName: "Studio Mac"}, []item{{title: "Dididesk: Ready"}}},
		{tray.State{Status: tray.StatusConnected, ViewerName: "Chrome"}, []item{
			{title: "Chrome is connected"}, {title: "Disconnect", command: commandDisconnect},
		}},
		{tray.State{Status: tray.StatusConnected}, []item{
			{title: "Someone is connected"}, {title: "Disconnect", command: commandDisconnect},
		}},
	} {
		if got := menu(test.state, allGranted); !reflect.DeepEqual(got, slices.Concat(test.want, always)) {
			t.Errorf("%+v: menu %+v", test.state, got)
		}
	}
}

func TestTheMenuPointsAtTheMostImportantThing(t *testing.T) {
	for _, test := range []struct {
		state   tray.State
		granted access
		want    string
	}{
		{tray.State{Notice: "x", Problem: "y"}, access{}, "Someone new has access…"},
		{tray.State{Problem: "y"}, access{}, "Something needs your attention…"},
		{tray.State{}, access{}, "Screen Recording is off…"},
		{tray.State{}, access{screenRecording: true}, "Accessibility is off…"},
	} {
		items := menu(test.state, test.granted)
		if items[1] != (item{title: test.want, command: commandShowHome}) {
			t.Errorf("%+v: menu %+v", test.state, items)
		}
	}
}

func TestTheMenuNeverHoldsACode(t *testing.T) {
	for _, status := range []tray.Status{tray.StatusUnpaired, tray.StatusReady, tray.StatusConnected} {
		state := tray.State{Status: status, PairingCode: "SECRET", RecoveryCode: "SECRET"}
		if strings.Contains(strings.Join(titles(menu(state, allGranted)), " "), "SECRET") {
			t.Errorf("status %d: %q", status, titles(menu(state, allGranted)))
		}
	}
}

func TestNoticeMarksTheMenuBarInEveryStatus(t *testing.T) {
	for _, status := range []tray.Status{
		tray.StatusUnpaired, tray.StatusOffline, tray.StatusReady, tray.StatusConnected,
	} {
		quiet := iconFor(tray.State{Status: status}, allGranted)
		loud := iconFor(tray.State{Status: status, Notice: "New pairing"}, allGranted)
		if quiet.title != "" || loud.title != "New access" || loud.dimmed {
			t.Errorf("status %d: %+v then %+v", status, quiet, loud)
		}
		if loud.asset != quiet.asset {
			t.Errorf("status %d: the notice hides the connection state", status)
		}
	}
}

func TestNamesChosenByOthersCannotReshapeTheMenu(t *testing.T) {
	for name, want := range map[string]string{
		"line\none\r\ttwo":       "line one two",
		"abc\u202edcba\u2066":    "abcdcba",
		"  \u200f ":              "Unnamed",
		strings.Repeat("x", 100): strings.Repeat("x", nameLength-1) + "…",
		"Zoë 👩\u200d💻":           "Zoë 👩\u200d💻",
	} {
		if got := displayName(name); got != want {
			t.Errorf("%q shown as %q, want %q", name, got, want)
		}
	}
	state := tray.State{
		Status: tray.StatusConnected, MachineName: "m\u202e", ViewerName: "a\u202eb", Notice: "new \u202edevice",
		Problem: "p\nq\u202e", Server: "https://\u202e", Access: []tray.Access{{ID: "1", Name: "c\nd", Fingerprint: "e\u202ef"}},
	}
	shown := titles(menu(state, allGranted))
	for _, content := range []page{homePage(state, allGranted, serverForm{}), settingsPage(state)} {
		shown = append(shown, textsOf(content)...)
	}
	for _, text := range shown {
		if strings.ContainsAny(text, "\n\u202e") {
			t.Errorf("unfiltered text %q", text)
		}
	}
}

func TestIconChangesWhileSomeoneIsConnected(t *testing.T) {
	ready := iconFor(tray.State{Status: tray.StatusReady}, allGranted)
	connected := iconFor(tray.State{Status: tray.StatusConnected}, allGranted)
	if ready.symbol == connected.symbol || ready.asset == connected.asset {
		t.Error("connected uses the idle picture")
	}
	if iconFor(tray.State{Status: tray.StatusConnected, Problem: "x"}, access{}) != connected {
		t.Error("a problem hides that someone is connected")
	}
	if iconFor(tray.State{Status: tray.StatusReady}, access{accessibility: true}).symbol == ready.symbol {
		t.Error("a missing permission looks like all is well")
	}
	if ready.dimmed || !iconFor(tray.State{Status: tray.StatusOffline}, allGranted).dimmed {
		t.Error("only an idle host that cannot be reached is dimmed")
	}
}
