package layout

import (
	"image"

	"github.com/lucideproxy/opendesk/host/internal/tray/panel"
	"github.com/lucideproxy/opendesk/host/internal/tray/windows/look"
)

const (
	pageWidth     = 420
	pageMargin    = 16
	pageTop       = 8
	pictureHeight = 144
	pictureGap    = 4
	cardPadding   = 16
	cardGap       = 12
	monitorSize   = 20
	monitorGap    = 12
	dotSize       = 7
	dotGap        = 8
	statusGap     = 3
)

func Page(content panel.Page, grid Grid) Plan {
	b := grid.builder(pageWidth, pageMargin+cardPadding, pageTop)
	if content.Picture != "" {
		if !grid.HidePicture {
			b.picture(content.Picture)
		}
		b.card(func() { b.header(content) })
	}
	for _, blocks := range content.Cards {
		b.card(func() { b.blocks(blocks) })
	}
	b.skip(pageMargin - cardGap)
	return Plan{Size: image.Pt(b.Pixels(pageWidth), b.below), Parts: b.parts}
}

func (b *builder) picture(name string) {
	area := image.Rect(0, 0, b.Pixels(pageWidth), b.Pixels(pictureHeight))
	b.add(Part{Kind: KindPicture, Area: area, On: name == "desk"})
	b.below = area.Max.Y + b.Pixels(pictureGap)
}

func (b *builder) card(fill func()) {
	index, top, padding := len(b.parts), b.below, b.Pixels(cardPadding)
	b.add(Part{Kind: KindCard})
	b.below += padding
	fill()
	b.below += padding
	b.parts[index].Area = image.Rect(b.left-padding, top, b.right+padding, b.below)
	b.skip(cardGap)
}

func (b *builder) header(content panel.Page) {
	var action Part
	if len(content.Actions) > 0 {
		action = b.button(content.Actions[0], smallButtonHeight)
	}
	size, dot, first := b.Pixels(monitorSize), b.Pixels(dotSize), len(b.parts)
	indent := size + b.Pixels(monitorGap)
	row := b.beside([]line{
		{text: content.Title, font: FontStrong, ink: look.InkText, indent: indent},
		{text: content.Status, font: FontDetail, ink: look.InkMuted, indent: indent + dot + b.Pixels(dotGap)},
	}, statusGap, action)
	status := b.parts[first+1].Area
	b.add(Part{Kind: KindMonitor, Area: middle(image.Rect(b.left, row.Min.Y, b.left+size, row.Max.Y), size)})
	beside := image.Rect(b.left+indent, status.Min.Y, b.left+indent+dot, status.Min.Y+b.line(FontDetail))
	b.add(Part{Kind: KindDot, Area: middle(beside, dot), Ink: inkFor(content.Tone)})
}

func inkFor(tone panel.Tone) look.Ink {
	switch tone {
	case panel.ToneGood:
		return look.InkGood
	case panel.ToneWarn:
		return look.InkWarn
	default:
		return look.InkIdle
	}
}
