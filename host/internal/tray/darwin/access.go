//go:build darwin

package darwin

import (
	"github.com/lucideproxy/opendesk/host/internal/tray"
	"github.com/lucideproxy/opendesk/host/internal/tray/panel"
)

const (
	commandAllowScreenRecording = panel.FirstSystemCommand + iota
	commandAllowAccessibility
)

const (
	privacySettings         = "x-apple.systempreferences:com.apple.settings.PrivacySecurity.extension"
	screenRecordingSettings = privacySettings + "?Privacy_ScreenCapture"
	accessibilitySettings   = privacySettings + "?Privacy_Accessibility"
)

type access struct{ screenRecording, accessibility bool }

func (a access) missing(state tray.State) panel.Card {
	var rows panel.Card
	if !a.screenRecording {
		purpose := "show this screen"
		if state.SoundSharing {
			purpose += " and share its sound"
		}
		rows = append(rows, panel.Block{
			Kind: panel.KindRow, Text: "Screen Recording is off",
			Detail:  "Needed to " + purpose + ". Reopen OpenDesk after turning it on.",
			Buttons: []panel.Button{{Title: "Turn On…", Command: commandAllowScreenRecording, Style: panel.StylePlain}},
		})
	}
	if !a.accessibility {
		rows = append(rows, panel.Block{
			Kind: panel.KindRow, Text: "Accessibility is off",
			Detail:  "Needed for the mouse and keyboard.",
			Buttons: []panel.Button{{Title: "Turn On…", Command: commandAllowAccessibility, Style: panel.StylePlain}},
		})
	}
	return rows
}

type accessRequests struct {
	screenRecording func()
	accessibility   func()
	openURL         func(url string)
}

func (r accessRequests) ask(chosen panel.Command) {
	switch chosen {
	case commandAllowScreenRecording:
		r.screenRecording()
		r.openURL(screenRecordingSettings)
	case commandAllowAccessibility:
		r.accessibility()
		r.openURL(accessibilitySettings)
	}
}
