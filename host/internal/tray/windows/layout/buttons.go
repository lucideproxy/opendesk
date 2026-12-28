package layout

import (
	"image"
	"slices"

	"github.com/lucideproxy/opendesk/host/internal/tray/panel"
)

const (
	buttonHeight      = 32
	smallButtonHeight = 28
	buttonPadding     = 24
	buttonBreath      = 8
	buttonGap         = 8
)

func (b *builder) button(described panel.Button, height float64) Part {
	return Part{
		Kind: KindButton, Text: described.Title, Font: FontBody, Button: described,
		Area: sized(
			b.length(FontBody, described.Title)+b.Pixels(buttonPadding),
			max(b.Pixels(height), b.line(FontBody)+b.Pixels(buttonBreath)),
		),
	}
}

func (b *builder) buttons(described []panel.Button) {
	parts, needed, gap := make([]Part, len(described)), 0, b.Pixels(buttonGap)
	for index, button := range primaryFirst(described) {
		parts[index] = b.button(button, buttonHeight)
		needed = max(needed, parts[index].Area.Dx())
	}
	if (needed+gap)*len(parts)-gap > b.room() {
		b.stacked(parts, gap)
		return
	}
	row := b.strip(parts[0].Area.Dy())
	edge := func(index int) int { return row.Min.X + (row.Dx()+gap)*index/len(parts) }
	for index, part := range parts {
		part.Area = image.Rect(edge(index), row.Min.Y, edge(index+1)-gap, row.Max.Y)
		b.add(part)
	}
}

func (b *builder) stacked(parts []Part, gap int) {
	for index, part := range parts {
		if index > 0 {
			b.below += gap
		}
		part.Area = b.strip(part.Area.Dy())
		b.add(part)
	}
}

func primaryFirst(described []panel.Button) []panel.Button {
	return slices.SortedStableFunc(slices.Values(described), func(a, b panel.Button) int {
		return rank(a.Style) - rank(b.Style)
	})
}

func rank(style panel.Style) int {
	if style == panel.StylePrimary {
		return 0
	}
	return 1
}

func sized(width, height int) image.Rectangle { return image.Rect(0, 0, width, height) }
