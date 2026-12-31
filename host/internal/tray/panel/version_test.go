package panel_test

import (
	"slices"
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/tray"
	"github.com/lucideproxy/opendesk/host/internal/tray/panel"
	"github.com/lucideproxy/opendesk/host/internal/tray/panel/paneltest"
)

func settingsWith(status tray.Status, update tray.Update) panel.Page {
	return panel.SettingsPage(words, tray.State{Status: status, Server: server, Version: "1.2.3", Update: update})
}

func offers(content panel.Page, command panel.Command) bool {
	return slices.ContainsFunc(paneltest.Buttons(content), func(press panel.Button) bool { return press.Command == command })
}

func TestTheVersionIsShownEvenWithoutUpdates(t *testing.T) {
	shown := settingsWith(tray.StatusReady, tray.Update{})
	if !slices.Contains(headings(shown), "Version 1.2.3") {
		t.Errorf("shows %q", headings(shown))
	}
	for _, command := range []panel.Command{
		panel.CommandCheckForUpdates, panel.CommandInstallUpdate, panel.CommandSetAutomaticUpdates,
	} {
		if offers(shown, command) {
			t.Errorf("a build without updates offers command %d", command)
		}
	}
}

func TestTheVersionRowFollowsTheUpdate(t *testing.T) {
	for _, test := range []struct {
		stage    tray.UpdateStage
		status   tray.Status
		detail   string
		command  panel.Command
		disabled bool
	}{
		{tray.UpdateUnknown, tray.StatusReady, "", panel.CommandCheckForUpdates, false},
		{tray.UpdateUnknown, tray.StatusConnected, "", panel.CommandCheckForUpdates, false},
		{tray.UpdateChecking, tray.StatusReady, "Checking for updates…", panel.CommandCheckForUpdates, true},
		{tray.UpdateCurrent, tray.StatusReady, "Up to date.", panel.CommandCheckForUpdates, false},
		{tray.UpdateAvailable, tray.StatusUnpaired, "Version 1.3.0 is available. OpenDesk reopens after installing it.", panel.CommandInstallUpdate, false},
		{tray.UpdateAvailable, tray.StatusConnected, "Version 1.3.0 is available. You can install it when nobody is connected.", panel.CommandInstallUpdate, true},
		{tray.UpdateWaiting, tray.StatusReady, "Version 1.3.0 will be installed in a moment.", panel.CommandInstallUpdate, false},
		{tray.UpdateWaiting, tray.StatusConnected, "Version 1.3.0 will be installed when nobody is connected.", panel.CommandInstallUpdate, true},
		{tray.UpdateDownloading, tray.StatusReady, "Downloading version 1.3.0…", panel.CommandInstallUpdate, true},
		{tray.UpdateInstalling, tray.StatusOffline, "Installing version 1.3.0. OpenDesk will reopen.", panel.CommandInstallUpdate, true},
	} {
		row := settingsWith(test.status, tray.Update{Offered: true, Stage: test.stage, Version: "1.3.0"}).Cards[1][0]
		button := row.Buttons[0]
		if row.Text != "Version 1.2.3" || row.Detail != test.detail || button.Command != test.command || button.Disabled != test.disabled {
			t.Errorf("stage %d with status %d shows %+v", test.stage, test.status, row)
		}
	}
}

func TestAutomaticUpdatesAreASwitch(t *testing.T) {
	for enabled, payload := range map[bool]string{true: "false", false: "true"} {
		card := settingsWith(tray.StatusReady, tray.Update{Offered: true, Automatic: enabled}).Cards[1]
		shown := card[len(card)-1]
		if shown.Kind != panel.KindSwitch || shown.Text != "Automatic updates" || shown.On != enabled ||
			shown.Buttons[0].Command != panel.CommandSetAutomaticUpdates || shown.Buttons[0].Payload != payload {
			t.Errorf("switch %+v", shown)
		}
	}
}

func TestAFailedUpdateIsExplainedBesideTheVersion(t *testing.T) {
	card := settingsWith(tray.StatusReady, tray.Update{Offered: true, Problem: "No\nnetwork\u202e."}).Cards[1]
	if card[1].Kind != panel.KindProblem || card[1].Text != "No network." {
		t.Errorf("shows %+v", card)
	}
	if card[0].Buttons[0].Command != panel.CommandCheckForUpdates || card[0].Buttons[0].Disabled {
		t.Errorf("no way to try again: %+v", card[0])
	}
}

func TestMacPreviewWarnsBeforeInstallation(t *testing.T) {
	card := settingsWith(tray.StatusReady, tray.Update{Offered: true, ConfirmInstall: true, Stage: tray.UpdateAvailable, Version: "1.3.0"}).Cards[1]
	if len(card) != 3 || card[1].Kind != panel.KindNote || card[2].Text != "Automatic update checks" {
		t.Fatalf("missing confirmation guidance: %+v", card)
	}
}
