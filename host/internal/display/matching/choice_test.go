package matching

import (
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/display"
)

var usual = []Mode{
	at(800, 600, 60), at(1024, 768, 60), at(1024, 768, 75), at(1280, 720, 60), at(1280, 800, 60), at(1280, 1024, 60),
	at(1440, 900, 60), at(1600, 900, 60), at(1680, 1050, 60), at(1920, 1080, 50), at(1920, 1080, 59), at(1920, 1080, 60),
}

func TestTheClosestModeIsChosen(t *testing.T) {
	large := at(3840, 2160, 60)
	for name, test := range map[string]struct {
		viewport display.Size
		scale    float64
		original Mode
		offered  []Mode
		want     Mode
	}{
		"laptop":                {display.Size{Width: 1440, Height: 900}, 1, native, usual, at(1440, 900, 60)},
		"large laptop":          {display.Size{Width: 1728, Height: 1080}, 1, native, usual, at(1680, 1050, 60)},
		"same shape":            {display.Size{Width: 1920, Height: 1080}, 1, native, usual, native},
		"almost the same":       {display.Size{Width: 1920, Height: 1000}, 1, native, usual, native},
		"tablet":                {display.Size{Width: 1024, Height: 768}, 1, native, usual, at(1024, 768, 60)},
		"upright phone":         {display.Size{Width: 390, Height: 844}, 1, native, usual, at(1280, 1024, 60)},
		"sideways phone":        {display.Size{Width: 844, Height: 390}, 1.5, native, usual, native},
		"wide monitor":          {display.Size{Width: 3440, Height: 1440}, 1, native, usual, native},
		"scaled large display":  {display.Size{Width: 1920, Height: 1080}, 2, large, append(usual, large), large},
		"nothing else":          {display.Size{Width: 1440, Height: 900}, 1, native, []Mode{native}, native},
		"too small":             {display.Size{Width: 800, Height: 600}, 1, native, []Mode{at(800, 600, 60), native}, native},
		"another refresh rate":  {display.Size{Width: 1440, Height: 900}, 1, native, []Mode{at(1440, 900, 75), native}, native},
		"rounded refresh rate":  {display.Size{Width: 1440, Height: 900}, 1, native, []Mode{at(1440, 900, 59)}, at(1440, 900, 59)},
		"exact rate over close": {display.Size{Width: 1440, Height: 900}, 1, native, []Mode{at(1440, 900, 59), at(1440, 900, 60)}, at(1440, 900, 60)},
		"interlaced":            {display.Size{Width: 1440, Height: 900}, 1, native, []Mode{{Width: 1440, Height: 900, Hertz: 60, Depth: 32, Interlaced: true}}, native},
		"fewer colours":         {display.Size{Width: 1440, Height: 900}, 1, native, []Mode{{Width: 1440, Height: 900, Hertz: 60, Depth: 16}}, native},
		"turned":                {display.Size{Width: 900, Height: 1440}, 1, native, []Mode{{Width: 900, Height: 1440, Hertz: 60, Depth: 32, QuarterTurns: 1}}, native},
	} {
		chosen := test.original
		if options := better(pixels(display.Fit(test.viewport), test.scale), chosen, test.original, test.offered); len(options) > 0 {
			chosen = options[0]
		}
		if chosen != test.want {
			t.Errorf("%s: chose %v, want %v", name, chosen, test.want)
		}
	}
}

func TestASmallImprovementIsNotWorthAChange(t *testing.T) {
	wanted := pixels(display.Size{Width: 1500, Height: 900}, 1)
	if options := better(wanted, at(1440, 900, 60), native, usual); len(options) > 0 {
		t.Errorf("would change to %v", options[0])
	}
	if options := better(pixels(sameSize, 1), at(1440, 900, 60), native, nil); len(options) != 1 || options[0] != native {
		t.Errorf("would not go back to the original: %v", options)
	}
}
