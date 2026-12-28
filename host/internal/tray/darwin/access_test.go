//go:build darwin

package darwin

import (
	"slices"
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/tray"
	"github.com/lucideproxy/opendesk/host/internal/tray/panel"
	"github.com/lucideproxy/opendesk/host/internal/tray/panel/paneltest"
)

var allGranted = access{screenRecording: true, accessibility: true}

func TestEachMissingPermissionCanBeTurnedOn(t *testing.T) {
	for granted, want := range map[access][]panel.Command{
		allGranted:              nil,
		{accessibility: true}:   {commandAllowScreenRecording},
		{screenRecording: true}: {commandAllowAccessibility},
		{}:                      {commandAllowScreenRecording, commandAllowAccessibility},
	} {
		content := panel.HomePage(words, tray.State{Status: tray.StatusReady}, granted.missing(), panel.ServerForm{})
		var got []panel.Command
		for _, part := range paneltest.Blocks(content) {
			got = append(got, part.Buttons[0].Command)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%+v: %v", granted, got)
		}
	}
}

func TestTheMenuNamesTheMissingPermission(t *testing.T) {
	for granted, want := range map[access]string{
		{}:                      "Screen Recording is off…",
		{screenRecording: true}: "Accessibility is off…",
	} {
		if got := panel.Menu(tray.State{}, granted.missing())[1]; got != (panel.Item{Title: want, Command: panel.CommandShowHome}) {
			t.Errorf("%+v: %+v", granted, got)
		}
	}
}

func TestAClickAsksForThePermissionThenOpensItsPane(t *testing.T) {
	const base = "open x-apple.systempreferences:com.apple.settings.PrivacySecurity.extension?"
	r := paneltest.NewRecorder()
	effects := r.Effects(words)
	effects.AskSystem = accessRequests{
		screenRecording: func() { r.Record("ask for screen recording") },
		accessibility:   func() { r.Record("ask for accessibility") },
		openURL:         effects.OpenURL,
	}.ask
	effects.Perform(commandAllowScreenRecording, "", tray.State{})
	r.Expect(t, "ask for screen recording", base+"Privacy_ScreenCapture")
	effects.Perform(commandAllowAccessibility, "", tray.State{})
	r.Expect(t, "ask for accessibility", base+"Privacy_Accessibility")
}
