package panel_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/tray"
	"github.com/lucideproxy/opendesk/host/internal/tray/panel"
	"github.com/lucideproxy/opendesk/host/internal/tray/panel/paneltest"
)

var words = panel.Words{
	ThisMachine: "this Mac", LockedPairing: "The saved pairing is locked.", StartAtLogin: "Start at login",
	FitScreen: "Virtual monitor", HowItFits: "Shares a separate screen.",
}

var permissions = panel.Card{
	{Kind: panel.KindRow, Text: "Seeing is off", Buttons: []panel.Button{{Title: "Turn On…", Command: panel.FirstSystemCommand}}},
	{Kind: panel.KindRow, Text: "Touching is off", Buttons: []panel.Button{{Title: "Turn On…", Command: panel.FirstSystemCommand + 1}}},
}

func TestEverySentenceNamesTheMachineTheSystemsWay(t *testing.T) {
	other := panel.Words{
		ThisMachine: "this toaster", LockedPairing: "Crumbs.", StartAtLogin: "Start at toast",
		FitScreen: "Fit the bread", HowItFits: "Slices it.",
	}
	r := paneltest.NewRecorder()
	var said []string
	for _, state := range []tray.State{
		{CanStartOver: true}, {Server: server}, {Server: server, SignInURL: "CODE"},
		{Status: tray.StatusConnected, Server: server, CanShareSound: true},
		{Status: tray.StatusReady, Server: server, CanStartAtLogin: true, CanUseVirtualMonitor: true, CanShareSound: true, Access: []tray.Access{{ID: "1", IsService: true}}},
	} {
		said = append(said, paneltest.Texts(panel.HomePage(other, state, nil, panel.ServerForm{}))...)
		said = append(said, paneltest.Texts(panel.SettingsPage(other, state))...)
		for _, chosen := range []panel.Command{panel.CommandPairWithApp, panel.CommandStartOver, panel.CommandUnpair, panel.CommandRemoveAccess} {
			r.Effects(other).Perform(chosen, "1", state)
		}
	}
	for _, asked := range r.Asked {
		said = append(said, asked.Question, asked.Detail)
	}
	for _, want := range []string{
		"Sign in on this toaster again", "Sign in on this toaster", "Unpair this toaster", "Start over on this toaster?",
		"The app you enter the code in can see and control this toaster until you remove it. Only use an app you trust, and don't share the code with anyone.",
		"Unpair this toaster?", "Start at toast", "Fit the bread", "Slices it.", "Keeps this toaster reachable after a restart.",
		"Lets viewers hear what this toaster plays, never its microphone.",
		"You can't turn it on while someone is connected, because they may be the one using this toaster. Disconnect them first.",
		"Crumbs. Start over to sign in again, then remove the old entry in your dashboard.",
		"Nobody yet. Sign in on this toaster to add it to your account.",
	} {
		if !slices.Contains(said, want) {
			t.Errorf("nothing says %q", want)
		}
	}
	if all := strings.Join(said, "\n"); strings.Contains(all, "Mac") {
		t.Errorf("another system's word is left in:\n%s", all)
	}
}
