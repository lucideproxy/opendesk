package paneltest

import (
	"slices"
	"strings"

	"github.com/lucideproxy/opendesk/host/internal/tray/panel"
)

func Titles(items []panel.Item) []string {
	var all []string
	for _, entry := range items {
		all = append(all, entry.Title)
	}
	return all
}

func Blocks(content panel.Page) []panel.Block {
	var all []panel.Block
	for _, blocks := range content.Cards {
		all = append(all, blocks...)
	}
	return all
}

func Buttons(content panel.Page) []panel.Button {
	all := slices.Clone(content.Actions)
	for _, part := range Blocks(content) {
		all = append(all, part.Buttons...)
	}
	return all
}

func Texts(content panel.Page) []string {
	all := []string{content.Title, content.Status}
	for _, part := range Blocks(content) {
		all = append(all, part.Text)
		all = append(all, strings.Split(part.Detail, "\n")...)
	}
	for _, press := range Buttons(content) {
		all = append(all, press.Title)
	}
	return all
}
