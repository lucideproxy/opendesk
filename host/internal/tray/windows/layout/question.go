package layout

import (
	"image"

	"github.com/lucideproxy/opendesk/host/internal/tray/panel"
	"github.com/lucideproxy/opendesk/host/internal/tray/windows/look"
)

const (
	questionWidth  = 380
	questionMargin = 20
	questionTop    = 4
	questionGap    = 20
)

func Question(asked panel.Confirmation, answers []panel.Button, grid Grid) Plan {
	b := grid.builder(questionWidth, questionMargin, questionTop)
	b.text(line{text: asked.Question, font: FontStrong, ink: look.InkText})
	b.skip(headingGap)
	b.text(line{text: asked.Detail, font: FontBody, ink: look.InkMuted})
	b.skip(questionGap)
	b.buttons(answers)
	b.skip(questionMargin)
	return Plan{Size: image.Pt(b.Pixels(questionWidth), b.below), Parts: b.parts}
}
