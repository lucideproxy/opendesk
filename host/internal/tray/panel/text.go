package panel

import (
	"strings"
	"unicode"
)

const (
	nameLength = 40
	dateLayout = "2 January 2006"
	timeLayout = "3:04 PM"
)

func Printable(text string) string {
	visible := strings.Map(func(r rune) rune {
		switch {
		case unicode.Is(unicode.Bidi_Control, r):
			return -1
		case unicode.IsControl(r):
			return ' '
		default:
			return r
		}
	}, text)
	return strings.Join(strings.Fields(visible), " ")
}

func DisplayName(name string) string {
	shown := []rune(Printable(name))
	switch {
	case len(shown) == 0:
		return "Unnamed"
	case len(shown) > nameLength:
		return string(shown[:nameLength-1]) + "…"
	default:
		return string(shown)
	}
}
