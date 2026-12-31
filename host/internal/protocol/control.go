package protocol

import (
	"math"
	"regexp"

	"github.com/lucideproxy/opendesk/host/internal/protocol/fields"
)

const (
	pointerRange    = 65_535
	maxTextLength   = 256
	maxViewportSide = 16_384
)

var (
	keyCodePattern = regexp.MustCompile(`^[A-Za-z0-9]{1,32}$`)

	textPattern = regexp.MustCompile(`^\P{Cc}+$`)

	controlFromViewer = parsers{
		"key":      parseKey,
		"text":     parseText,
		"button":   parseButton,
		"wheel":    parseWheel,
		"release":  parseRelease,
		"settings": parseSettings,
		"viewport": parseViewport,
		"sound":    parseSound,
		"ping":     parsePing,
		"gamepad":  parseGamepad,
	}
	controlFromHost = parsers{
		"display": parseDisplay,
		"pong":    parsePong,
		"stats":   parseStats,
		"notice":  parseNotice,

		"cursor-shape": parseCursorShape,
		"cursor":       parseCursor,
		"gamepad":      parseGamepadStatus,
	}
)

type Position struct{ X, Y uint16 }

func (p Position) Fractions() (x, y float64) {
	return float64(p.X) / pointerRange, float64(p.Y) / pointerRange
}

type Key struct {
	Code string `json:"code"`
	Down bool   `json:"down"`
}

type Text struct {
	Text string `json:"text"`
}

type Button struct {
	Button int     `json:"button"`
	Down   bool    `json:"down"`
	X      *uint16 `json:"x,omitempty"`
	Y      *uint16 `json:"y,omitempty"`
}

func (b Button) Position() (Position, bool) {
	if b.X == nil || b.Y == nil {
		return Position{}, false
	}
	return Position{X: *b.X, Y: *b.Y}, true
}

type Wheel struct {
	DX float64 `json:"dx"`
	DY float64 `json:"dy"`
}

type Release struct{}

type Settings struct {
	MaxKbps int           `json:"maxKbps"`
	MaxFPS  int           `json:"maxFps"`
	Size    *SettingsSize `json:"size,omitempty"`
}

type SettingsSize struct {
	MaxWidth  int  `json:"maxWidth"`
	MaxHeight int  `json:"maxHeight"`
	Keep      bool `json:"keep"`
}

type Viewport struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

type Sound struct {
	On bool `json:"on"`
}

type Ping struct {
	ID   float64 `json:"id"`
	Time float64 `json:"time"`
}

type Display struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

type Pong struct {
	ID   float64 `json:"id"`
	Time float64 `json:"time"`
}

type Stats struct {
	FPS      float64 `json:"fps"`
	Kbps     float64 `json:"kbps"`
	EncodeMs float64 `json:"encodeMs"`
}

type Notice struct {
	Code NoticeCode `json:"code"`
}

func (Key) Type() string      { return "key" }
func (Text) Type() string     { return "text" }
func (Button) Type() string   { return "button" }
func (Wheel) Type() string    { return "wheel" }
func (Release) Type() string  { return "release" }
func (Settings) Type() string { return "settings" }
func (Viewport) Type() string { return "viewport" }
func (Sound) Type() string    { return "sound" }
func (Ping) Type() string     { return "ping" }
func (Display) Type() string  { return "display" }
func (Pong) Type() string     { return "pong" }
func (Stats) Type() string    { return "stats" }
func (Notice) Type() string   { return "notice" }

func ParseControlFromViewer(data []byte) (Message, error) { return controlFromViewer.parse(data) }

func ParseControlFromHost(data []byte) (Message, error) { return controlFromHost.parse(data) }

func parseKey(r *fields.Reader) Message {
	return Key{Code: r.Match("code", keyCodePattern), Down: r.Bool("down")}
}

func parseText(r *fields.Reader) Message {
	text := r.Match("text", textPattern)
	if fields.Length(text) > maxTextLength {
		r.Fail("text", "is too long")
	}
	return Text{Text: text}
}

func parseButton(r *fields.Reader) Message {
	message := Button{Button: int(r.Integer("button", 0, 4)), Down: r.Bool("down")}
	if r.Has("x") {
		message.X = new(uint16(r.Integer("x", 0, pointerRange)))
	}
	if r.Has("y") {
		message.Y = new(uint16(r.Integer("y", 0, pointerRange)))
	}
	return message
}

func parseWheel(r *fields.Reader) Message {
	return Wheel{DX: r.Number("dx"), DY: r.Number("dy")}
}

func parseRelease(*fields.Reader) Message { return Release{} }

func parseSettings(r *fields.Reader) Message {
	settings := Settings{
		MaxKbps: int(r.Integer("maxKbps", 250, 100_000)),
		MaxFPS:  int(r.Integer("maxFps", 1, 240)),
	}
	if r.Has("size") {
		size := r.Object("size")
		width, height := readMaxSize(size)
		settings.Size = &SettingsSize{MaxWidth: width, MaxHeight: height, Keep: size.Bool("keep")}
		r.Adopt("size", size)
	}
	return settings
}

func parseViewport(r *fields.Reader) Message {
	return Viewport{
		Width:  int(r.Integer("width", 1, maxViewportSide)),
		Height: int(r.Integer("height", 1, maxViewportSide)),
	}
}

func parseSound(r *fields.Reader) Message { return Sound{On: r.Bool("on")} }

func parsePing(r *fields.Reader) Message { return Ping{ID: r.Number("id"), Time: r.Number("time")} }

func parseDisplay(r *fields.Reader) Message {
	return Display{
		Width:  int(r.Integer("width", 1, math.MaxInt32)),
		Height: int(r.Integer("height", 1, math.MaxInt32)),
	}
}

func parsePong(r *fields.Reader) Message { return Pong{ID: r.Number("id"), Time: r.Number("time")} }

func parseStats(r *fields.Reader) Message {
	return Stats{FPS: r.Number("fps"), Kbps: r.Number("kbps"), EncodeMs: r.Number("encodeMs")}
}

func parseNotice(r *fields.Reader) Message {
	return Notice{Code: fields.OneOf(r, "code", noticeCodes...)}
}
