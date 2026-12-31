package panel_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/tray"
	"github.com/lucideproxy/opendesk/host/internal/tray/panel"
	"github.com/lucideproxy/opendesk/host/internal/tray/panel/paneltest"
)

func TestTheMenuIsShort(t *testing.T) {
	always := []panel.Item{
		{Separator: true},
		{Title: "Open OpenDesk", Command: panel.CommandShowHome},
		{Title: "Settings…", Command: panel.CommandShowSettings},
		{Separator: true},
		{Title: "Quit OpenDesk", Command: panel.CommandQuit},
	}
	for _, test := range []struct {
		state tray.State
		want  []panel.Item
	}{
		{tray.State{Status: tray.StatusReady, MachineName: "Studio Mac"}, []panel.Item{{Title: "OpenDesk: Ready"}}},
		{tray.State{Status: tray.StatusConnected, ViewerName: "Chrome"}, []panel.Item{
			{Title: "Chrome is connected"}, {Title: "Disconnect", Command: panel.CommandDisconnect},
		}},
		{tray.State{Status: tray.StatusConnected}, []panel.Item{
			{Title: "Someone is connected"}, {Title: "Disconnect", Command: panel.CommandDisconnect},
		}},
	} {
		if got := panel.Menu(test.state, nil); !reflect.DeepEqual(got, slices.Concat(test.want, always)) {
			t.Errorf("%+v: menu %+v", test.state, got)
		}
	}
}

func TestTheMenuPointsAtTheMostImportantThing(t *testing.T) {
	for _, test := range []struct {
		state   tray.State
		missing panel.Card
		want    string
	}{
		{tray.State{Notice: "x", Problem: "y"}, permissions, "Someone new has access…"},
		{tray.State{Problem: "y"}, permissions, "Something needs your attention…"},
		{tray.State{}, permissions, "Seeing is off…"},
		{tray.State{}, permissions[1:], "Touching is off…"},
	} {
		items := panel.Menu(test.state, test.missing)
		if items[1] != (panel.Item{Title: test.want, Command: panel.CommandShowHome}) {
			t.Errorf("%+v: menu %+v", test.state, items)
		}
	}
}

func TestTheMenuNeverHoldsACode(t *testing.T) {
	for _, status := range []tray.Status{tray.StatusUnpaired, tray.StatusReady, tray.StatusConnected} {
		shown := paneltest.Titles(panel.Menu(tray.State{Status: status, SignInURL: "SECRET", PairingCode: "SECRET"}, nil))
		if strings.Contains(strings.Join(shown, " "), "SECRET") {
			t.Errorf("status %d: %q", status, shown)
		}
	}
}

func TestNamesChosenByOthersCannotReshapeTheMenu(t *testing.T) {
	for name, want := range map[string]string{
		"line\none\r\ttwo":       "line one two",
		"abc\u202edcba\u2066":    "abcdcba",
		"  \u200f ":              "Unnamed",
		strings.Repeat("x", 100): strings.Repeat("x", 39) + "…",
		"Zoë 👩\u200d💻":           "Zoë 👩\u200d💻",
	} {
		if got := panel.DisplayName(name); got != want {
			t.Errorf("%q shown as %q, want %q", name, got, want)
		}
	}
	state := tray.State{
		Status: tray.StatusConnected, MachineName: "m\u202e", ViewerName: "a\u202eb", Notice: "new \u202edevice",
		Problem: "p\nq\u202e", Server: "https://\u202e", Access: []tray.Access{{ID: "1", Name: "c\nd", Fingerprint: "e\u202ef"}},
	}
	shown := paneltest.Titles(panel.Menu(state, nil))
	for _, content := range []panel.Page{home(state), panel.SettingsPage(words, state)} {
		shown = append(shown, paneltest.Texts(content)...)
	}
	for _, text := range shown {
		if strings.ContainsAny(text, "\n\u202e") {
			t.Errorf("unfiltered text %q", text)
		}
	}
}
