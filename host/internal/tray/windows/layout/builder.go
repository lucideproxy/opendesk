package layout

import (
	"image"

	"github.com/lucideproxy/opendesk/host/internal/tray/windows/look"
)

type builder struct {
	Grid
	left, right int
	below       int
	parts       []Part
}

type line struct {
	text   string
	font   Font
	ink    look.Ink
	indent int
}

func (g Grid) builder(width, inset, top float64) *builder {
	return &builder{Grid: g, left: g.Pixels(inset), right: g.Pixels(width) - g.Pixels(inset), below: g.Pixels(top)}
}

func (b *builder) add(part Part) { b.parts = append(b.parts, part) }

func (b *builder) skip(units float64) { b.below += b.Pixels(units) }

func (b *builder) room() int { return b.right - b.left }

func (b *builder) strip(height int) image.Rectangle {
	area := image.Rect(b.left, b.below, b.right, b.below+height)
	b.below = area.Max.Y
	return area
}

func (b *builder) text(shown line) {
	height := b.Measure(shown.font, shown.text, b.room()).Y
	b.add(Part{Kind: KindLabel, Area: b.strip(height), Text: shown.text, Font: shown.font, Ink: shown.ink})
}

func (b *builder) beside(lines []line, gap float64, trailing Part) image.Rectangle {
	room := b.room()
	if !trailing.Area.Empty() {
		room -= trailing.Area.Dx() + b.Pixels(controlGap)
	}
	between, labels, used := b.Pixels(gap), make([]Part, len(lines)), 0
	for index, shown := range lines {
		if index > 0 {
			used += between
		}
		area := image.Rect(shown.indent, used, room, used+b.Measure(shown.font, shown.text, room-shown.indent).Y)
		labels[index] = Part{Kind: KindLabel, Area: area, Text: shown.text, Font: shown.font, Ink: shown.ink}
		used = area.Max.Y
	}
	row := b.strip(max(used, trailing.Area.Dy()))
	start := row.Min.Add(image.Pt(0, (row.Dy()-used)/2))
	for _, label := range labels {
		label.Area = label.Area.Add(start)
		b.add(label)
	}
	if !trailing.Area.Empty() {
		trailing.Area = trailing.Area.Add(image.Pt(row.Max.X-trailing.Area.Dx(), row.Min.Y+(row.Dy()-trailing.Area.Dy())/2))
		b.add(trailing)
	}
	return row
}

func middle(area image.Rectangle, height int) image.Rectangle {
	top := area.Min.Y + (area.Dy()-height)/2
	return image.Rect(area.Min.X, top, area.Max.X, top+height)
}
