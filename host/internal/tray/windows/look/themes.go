package look

import "github.com/lucideproxy/opendesk/host/internal/tray/windows/raster"

const (
	violet        = 0x5f3bf5
	white         = 0xffffff
	disabledShare = 0.5
)

type tones struct {
	background, card, border                raster.Color
	box, boxBorder, boxHovered, boxPressed  raster.Color
	violetHovered, violetPressed            raster.Color
	ring, text, muted, danger               raster.Color
	idle, good, warn                        raster.Color
	knob, track, trackHovered, trackPressed raster.Color
	dangerFill, dangerHovered, dangerPress  float64
	awake, asleep                           Ramp
}

var Dark = tones{
	background: 0x08070c, card: 0x121018, border: 0x282436,
	box: 0x1b1826, boxBorder: 0x35314a, boxHovered: 0x282436, boxPressed: 0x211e2c,
	violetHovered: 0x5032c9, violetPressed: 0x442ca8,
	ring: 0x7c5cff, text: 0xf5f3fb, muted: 0xb0abc0, danger: 0xff7280,
	idle: 0x8a859b, good: 0x63dfa0, warn: 0xf3bd55,
	knob: 0xf5f3fb, track: 0x35314a, trackHovered: 0x403b58, trackPressed: 0x2e2a40,
	dangerFill: 0.2, dangerHovered: 0.27, dangerPress: 0.15,
	awake:  Ramp{0x190b4c, 0x2c1589, 0x4421c9, 0x5f3bf5, 0x7c5cff, 0xc6b6ff, 0xf3efff},
	asleep: Ramp{0x070707, 0x0e0e0e, 0x151515, 0x202020, 0x2c2c2c, 0x4c4c4c, 0x606060},
}.palette()

var Light = tones{
	background: 0xf6f5fa, card: 0xffffff, border: 0xe4e1ee,
	box: 0xfaf9fd, boxBorder: 0xd3cfe2, boxHovered: 0xf0eef7, boxPressed: 0xe9e6f2,
	violetHovered: 0x4f2ee0, violetPressed: 0x4421c9,
	ring: 0x5f3bf5, text: 0x16131f, muted: 0x5f5a70, danger: 0xb91f36,
	idle: 0x8a859b, good: 0x1f9d5f, warn: 0xb7791f,
	knob: 0xffffff, track: 0x8a859b, trackHovered: 0x7a758c, trackPressed: 0x6c677e,
	dangerFill: 0.1, dangerHovered: 0.17, dangerPress: 0.07,
	awake:  Ramp{0xe2d9ff, 0xc6b6ff, 0x7c5cff, 0x5f3bf5, 0x4421c9, 0xe2d9ff, 0xffffff},
	asleep: Ramp{0xeeecf3, 0xe4e1eb, 0xd6d2e0, 0xc6c1d3, 0xb6b0c6, 0xeeecf3, 0xffffff},
}.palette()

func (t tones) palette() *Palette {
	flat := func(fill, text raster.Color) Surface { return Surface{Fill: fill, Border: fill, Text: text} }
	outlined := func(fill raster.Color) Surface { return Surface{Fill: fill, Border: t.boxBorder, Text: t.text} }
	danger := func(share float64) Surface { return flat(t.danger.Over(t.card, share), t.danger) }
	filled := t.reactions(flat(violet, white), flat(t.violetHovered, white), flat(t.violetPressed, white))
	return &Palette{
		Background: t.background, Card: t.card, Border: t.border,
		Box: t.box, BoxBorder: t.boxBorder, BoxFocus: t.ring, Ring: t.ring,
		Awake: t.awake, Asleep: t.asleep,
		inks: [inkCount]raster.Color{
			InkText: t.text, InkMuted: t.muted, InkDanger: t.danger, InkIdle: t.idle, InkGood: t.good, InkWarn: t.warn,
		},
		plain:       t.reactions(outlined(t.box), outlined(t.boxHovered), outlined(t.boxPressed)),
		primary:     filled,
		danger:      t.reactions(danger(t.dangerFill), danger(t.dangerHovered), danger(t.dangerPress)),
		switchedOn:  filled,
		switchedOff: t.reactions(flat(t.track, t.knob), flat(t.trackHovered, t.knob), flat(t.trackPressed, t.knob)),
	}
}

func (t tones) reactions(resting, hovered, pressed Surface) Reactions {
	fill := resting.Fill.Over(t.card, disabledShare)
	return Reactions{Resting: resting, Hovered: hovered, Pressed: pressed, Disabled: {
		Fill: fill, Border: resting.Border.Over(t.card, disabledShare), Text: resting.Text.Over(fill, disabledShare),
	}}
}
