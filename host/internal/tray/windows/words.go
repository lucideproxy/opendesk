//go:build windows

package windows

import (
	"slices"
	"strings"

	"github.com/lucideproxy/opendesk/host/internal/tray/panel"
)

const appName = "OpenDesk"

var words = panel.Words{
	ThisMachine:   "this PC",
	LockedPairing: "Windows can't unlock the saved pairing.",
	StartAtLogin:  "Start with Windows",
	FitScreen:     "Match resolution",
	HowItFits:     "Changes this PC's resolution to the closest fit for your device, and back after you leave.",
}

func sentenceCase(title string) string {
	split := strings.Split(title, " ")
	for index := 1; index < len(split); index++ {
		if split[index] != appName {
			split[index] = strings.ToLower(split[index])
		}
	}
	return strings.Join(split, " ")
}

func inSentenceCase(content panel.Page) panel.Page {
	content.Actions = retitled(content.Actions)
	content.Cards = slices.Clone(content.Cards)
	for index, card := range content.Cards {
		content.Cards[index] = slices.Clone(card)
		for block := range card {
			content.Cards[index][block].Buttons = retitled(card[block].Buttons)
		}
	}
	return content
}

func retitled(buttons []panel.Button) []panel.Button {
	buttons = slices.Clone(buttons)
	for index := range buttons {
		buttons[index].Title = sentenceCase(buttons[index].Title)
	}
	return buttons
}
