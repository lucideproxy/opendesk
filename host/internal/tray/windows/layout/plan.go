package layout

import (
	"image"
	"math"

	"github.com/lucideproxy/opendesk/host/internal/tray/panel"
	"github.com/lucideproxy/opendesk/host/internal/tray/windows/look"
)

type Font int

const (
	FontStrong Font = iota
	FontBody
	FontDetail
	FontCode
	FontSmallCode
	FontCount
)

type Kind int

const (
	KindPicture Kind = iota
	KindCard
	KindDivider
	KindMonitor
	KindDot
	KindBox
	KindLabel
	KindCode
	KindField
	KindButton
	KindSwitch
)

func (k Kind) IsControl() bool { return k >= KindLabel }

type Part struct {
	Kind   Kind
	Area   image.Rectangle
	Text   string
	Name   string
	Hint   string
	Font   Font
	Ink    look.Ink
	On     bool
	Button panel.Button
}

type Plan struct {
	Size  image.Point
	Parts []Part
}

type Grid struct {
	Scale
	Measure     func(font Font, text string, width int) image.Point
	HidePicture bool
}

const unlimited = math.MaxInt16

func (g Grid) line(font Font) int { return g.Measure(font, "x", unlimited).Y }

func (g Grid) length(font Font, text string) int { return g.Measure(font, text, unlimited).X }
