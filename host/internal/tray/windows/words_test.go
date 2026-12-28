//go:build windows

package windows

import (
	"strings"
	"testing"
	"unicode"

	"github.com/lucideproxy/opendesk/host/internal/tray/panel"
	"github.com/lucideproxy/opendesk/host/internal/tray/panel/paneltest"
)

func TestTitlesReadLikeSentences(t *testing.T) {
	for title, want := range map[string]string{
		"Try Again": "Try again", "Open OpenDesk": "Open OpenDesk", "See Who Has Access": "See who has access",
		"Change Server…": "Change server…", "Connect": "Connect", "": "",
	} {
		if got := sentenceCase(title); got != want {
			t.Errorf("%q becomes %q, want %q", title, got, want)
		}
	}
}

func TestEveryButtonIsInSentenceCase(t *testing.T) {
	for _, sample := range paneltest.Samples() {
		original := sample.Page(words)
		shown := inSentenceCase(original)
		buttons := append([]panel.Button(nil), shown.Actions...)
		for _, card := range shown.Cards {
			for _, block := range card {
				buttons = append(buttons, block.Buttons...)
			}
		}
		for _, button := range buttons {
			_, rest, _ := strings.Cut(strings.ReplaceAll(button.Title, appName, ""), " ")
			if strings.ContainsFunc(rest, unicode.IsUpper) {
				t.Errorf("%s: %q", sample.Name, button.Title)
			}
		}
	}
}
