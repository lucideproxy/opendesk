package layout

import (
	"image"

	"github.com/lucideproxy/opendesk/host/internal/tray/panel"
	"github.com/lucideproxy/opendesk/host/internal/tray/windows/look"
)

const (
	blockGap     = 12
	headingGap   = 4
	detailGap    = 2
	controlGap   = 16
	switchWidth  = 32
	switchHeight = 18
	fieldHeight  = 32
	codeHeight   = 44
	boxPadding   = 10
	boxBreath    = 12
)

func (b *builder) blocks(content panel.Card) {
	for index, shown := range content {
		if index > 0 {
			b.separate(content[index-1].Kind, shown.Kind)
		}
		b.block(shown)
	}
}

func (b *builder) separate(above, below panel.Kind) {
	switch {
	case isSetting(above) && isSetting(below):
		b.skip(blockGap)
		b.add(Part{Kind: KindDivider, Area: b.strip(b.Hairline())})
		b.skip(blockGap)
	case above == panel.KindHeading && below == panel.KindText:
		b.skip(headingGap)
	default:
		b.skip(blockGap)
	}
}

func isSetting(kind panel.Kind) bool { return kind == panel.KindRow || kind == panel.KindSwitch }

func (b *builder) block(shown panel.Block) {
	switch shown.Kind {
	case panel.KindRow, panel.KindSwitch:
		b.setting(shown)
	case panel.KindCode:
		b.code(shown.Text)
	case panel.KindField:
		inside := b.box(fieldHeight, FontBody)
		b.add(Part{Kind: KindField, Area: inside, Text: shown.Text, Hint: shown.Detail, Font: FontBody, Ink: look.InkText})
	case panel.KindButtons:
		b.buttons(shown.Buttons)
	case panel.KindHeading:
		b.text(line{text: shown.Text, font: FontStrong, ink: look.InkText})
	case panel.KindProblem:
		b.text(line{text: shown.Text, font: FontBody, ink: look.InkDanger})
	default:
		b.text(line{text: shown.Text, font: FontBody, ink: look.InkMuted})
	}
}

func (b *builder) setting(shown panel.Block) {
	lines := []line{{text: shown.Text, font: FontBody, ink: look.InkText}}
	if shown.Detail != "" {
		lines = append(lines, line{text: shown.Detail, font: FontDetail, ink: look.InkMuted})
	}
	b.beside(lines, detailGap, b.control(shown))
}

func (b *builder) control(shown panel.Block) Part {
	switch {
	case len(shown.Buttons) == 0:
		return Part{}
	case shown.Kind == panel.KindSwitch:
		return Part{
			Kind: KindSwitch, Area: sized(b.Pixels(switchWidth), b.Pixels(switchHeight)),
			Text: shown.Text, On: shown.On, Button: shown.Buttons[0],
		}
	default:
		made := b.button(shown.Buttons[0], smallButtonHeight)
		made.Name = made.Text + ", " + shown.Text
		return made
	}
}

func (b *builder) code(text string) {
	inside, font := b.box(codeHeight, FontCode), FontCode
	if b.length(FontCode, text) > inside.Dx() {
		font = FontSmallCode
	}
	b.add(Part{Kind: KindCode, Area: middle(inside, b.line(font)), Text: text, Font: font, Ink: look.InkText})
}

func (b *builder) box(height float64, font Font) (inside image.Rectangle) {
	text, padding := b.line(font), b.Pixels(boxPadding)
	area := b.strip(max(b.Pixels(height), text+b.Pixels(boxBreath)))
	b.add(Part{Kind: KindBox, Area: area})
	return middle(image.Rect(area.Min.X+padding, area.Min.Y, area.Max.X-padding, area.Max.Y), text)
}
