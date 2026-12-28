//go:build windows

package windows

import (
	"fmt"
	"strings"
	"unicode/utf16"
)

func typed(text string) []rawInput {
	var events []rawInput
	for _, character := range strings.ReplaceAll(text, "\r\n", "\n") {
		switch character {
		case '\r', '\n':
			events = appendStroke(events, keystrokes["Enter"])
		case '\t':
			events = appendStroke(events, keystrokes["Tab"])
		default:
			for _, unit := range utf16.AppendRune(nil, character) {
				events = append(events,
					keyboardEvent(keyboardInput{scanCode: unit, flags: keyUnicode}),
					keyboardEvent(keyboardInput{scanCode: unit, flags: keyUnicode | keyRelease}))
			}
		}
	}
	return events
}

func appendStroke(events []rawInput, stroke keystroke) []rawInput {
	return append(events, stroke.event(true), stroke.event(false))
}

func (i *Injector) Text(text string) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	if err := i.ready(); err != nil {
		return err
	}
	events := typed(text)
	if len(events) == 0 {
		return nil
	}
	if err := i.send(events...); err != nil {
		return fmt.Errorf("text: %w", err)
	}
	return nil
}
