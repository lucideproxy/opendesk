package panel_test

import (
	"strings"
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/tray"
	"github.com/lucideproxy/opendesk/host/internal/tray/panel"
	"github.com/lucideproxy/opendesk/host/internal/tray/panel/paneltest"
)

func TestWindowButtonsReachTheirEffects(t *testing.T) {
	r := paneltest.NewRecorder()
	for _, press := range []struct {
		command panel.Command
		payload string
	}{
		{panel.CommandAskServer, ""}, {panel.CommandCancelServer, ""}, {panel.CommandSubmitServer, "desk.example.com"},
		{panel.CommandOpenPage, "https://desk.example.com/pair"}, {panel.CommandShowHome, ""}, {panel.CommandShowSettings, ""},
		{panel.CommandCopy, "CODE"},
	} {
		r.Effects(words).Perform(press.command, press.payload, tray.State{})
	}
	r.Expect(t, "edit server", "keep server", "submit desk.example.com", "open https://desk.example.com/pair",
		"show home", "show settings", "copy CODE")
}

func TestRemovingAccessNeedsConfirmation(t *testing.T) {
	state := tray.State{Access: []tray.Access{
		{ID: "keep", Name: "Mine", Fingerprint: "1111"},
		{ID: "drop", Name: "Stranger", Fingerprint: "2222"},
		{ID: "service", Name: "Paired service", Fingerprint: "3333", IsService: true},
	}}
	r := paneltest.NewRecorder()
	r.Answer = false
	r.Effects(words).Perform(panel.CommandRemoveAccess, "drop", state)
	r.Expect(t)

	r.Answer = true
	r.Effects(words).Perform(panel.CommandRemoveAccess, "drop", state)
	r.Expect(t, "remove drop")

	asked := r.Asked[len(r.Asked)-1]
	if !strings.Contains(asked.Question, "Stranger") ||
		asked.Detail != "Fingerprint 2222. It can't connect until it signs in again." {
		t.Errorf("asked %+v", asked)
	}

	r.Effects(words).Perform(panel.CommandRemoveAccess, "service", state)
	r.Expect(t, "remove service")
	if asked = r.Asked[len(r.Asked)-1]; !strings.Contains(asked.Detail, "until you pair this Mac again") {
		t.Errorf("asked %+v", asked)
	}

	r.Asked = nil
	r.Effects(words).Perform(panel.CommandRemoveAccess, "gone", state)
	r.Expect(t)
	if len(r.Asked) != 0 {
		t.Errorf("asked about an entry that no longer exists: %+v", r.Asked)
	}
}

func TestShowingACodeNeedsConfirmationOnce(t *testing.T) {
	r := paneltest.NewRecorder()
	r.Answer = false
	r.Effects(words).Perform(panel.CommandPairWithApp, "", tray.State{})
	r.Expect(t)

	r.Answer = true
	r.Effects(words).Perform(panel.CommandPairWithApp, "", tray.State{})
	r.Expect(t, "pair with app")
	if asked := r.Asked[len(r.Asked)-1]; !strings.Contains(asked.Detail, "see and control this Mac") {
		t.Errorf("asked %+v", asked)
	}

	r.Asked = nil
	r.Effects(words).Perform(panel.CommandPairWithApp, "", tray.State{PairingWithApp: true})
	r.Expect(t, "pair with app")
	if len(r.Asked) != 0 {
		t.Errorf("asked again for a new code: %+v", r.Asked)
	}
}

func TestStartingOverNeedsConfirmation(t *testing.T) {
	r := paneltest.NewRecorder()
	r.Answer = false
	r.Effects(words).Perform(panel.CommandStartOver, "", tray.State{})
	r.Expect(t)

	r.Answer = true
	r.Effects(words).Perform(panel.CommandStartOver, "", tray.State{})
	r.Expect(t, "start over")
}

func TestUnpairingNeedsConfirmation(t *testing.T) {
	r := paneltest.NewRecorder()
	r.Answer = false
	r.Effects(words).Perform(panel.CommandUnpair, "", tray.State{})
	r.Expect(t)

	r.Answer = true
	r.Effects(words).Perform(panel.CommandUnpair, "", tray.State{})
	r.Expect(t, "unpair")
	if asked := r.Asked[len(r.Asked)-1]; !strings.Contains(asked.Detail, "until you sign in again") {
		t.Errorf("asked %+v", asked)
	}
}

func TestUnpairingExplainsWhatHappensToTheOldEntry(t *testing.T) {
	for want, access := range map[string][]tray.Access{
		"tries to remove " + words.ThisMachine + " from your account": {{ID: "1"}},
		"If the old entry stays in your dashboard, remove it there.":  nil,
		"The service that added " + words.ThisMachine + " may still":  {{ID: "1", IsService: true}},
	} {
		r := paneltest.NewRecorder()
		r.Effects(words).Perform(panel.CommandUnpair, "", tray.State{Access: access})
		if asked := r.Asked[0]; !strings.Contains(asked.Detail, want) {
			t.Errorf("asked %+v without %q", asked, want)
		}
	}
}

func TestSavingTheSoundSettingAgainCannotChangeIt(t *testing.T) {
	r := paneltest.NewRecorder()
	r.Effects(words).Perform(panel.CommandSaveSoundSharing, "true", tray.State{})
	r.Expect(t, "save sound sharing")
}

func TestUpdateChoicesReachTheirActions(t *testing.T) {
	r := paneltest.NewRecorder()
	for _, press := range []struct {
		command panel.Command
		payload string
		want    string
	}{
		{panel.CommandSetAutomaticUpdates, "true", "automatic updates true"},
		{panel.CommandSetAutomaticUpdates, "false", "automatic updates false"},
		{panel.CommandCheckForUpdates, "", "check for updates"},
		{panel.CommandInstallUpdate, "", "install update"},
	} {
		r.Effects(words).Perform(press.command, press.payload, tray.State{})
		r.Expect(t, press.want)
	}
}

func TestCommandsWithoutAnActionDoNothing(t *testing.T) {
	quiet := paneltest.NewRecorder().Effects(words)
	quiet.Actions = tray.Actions{}
	state := tray.State{Access: []tray.Access{{ID: "1"}}}
	for _, chosen := range []panel.Command{
		panel.CommandPair, panel.CommandPairWithApp, panel.CommandStartOver, panel.CommandUnpair, panel.CommandDisconnect,
		panel.CommandRemoveAccess, panel.CommandDismissNotice, panel.CommandSetStartAtLogin, panel.CommandSetVirtualMonitor,
		panel.CommandSetSoundSharing, panel.CommandSaveSoundSharing, panel.CommandSetAutomaticUpdates,
		panel.CommandCheckForUpdates, panel.CommandInstallUpdate, panel.CommandQuit, panel.CommandNone,
	} {
		quiet.Perform(chosen, "1", state)
	}
}
