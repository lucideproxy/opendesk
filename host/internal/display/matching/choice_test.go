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
		"upright phone":         {display.Size{Width: 390, Height: 844}, 1, native, usual, at(1600, 900, 60)},
		"sideways phone":        {display.Size{Width: 844, Height: 390}, 1.5, native, usual, native},
		"wide monitor":          {display.Size{Width: 3440, Height: 1440}, 1, native, usual, native},
		"scaled large display":  {display.Size{Width: 1920, Height: 1080}, 2, large, append(usual, large), large},
		"nothing else":          {display.Size{Width: 1440, Height: 900}, 1, native, []Mode{native}, native},
		"too small":             {display.Size{Width: 800, Height: 600}, 1, native, []Mode{at(800, 600, 60), native}, native},
		"another refresh rate":  {display.Size{Width: 1440, Height: 900}, 1, native, []Mode{at(1440, 900, 75), native}, at(1440, 900, 75)},
		"rounded refresh rate":  {display.Size{Width: 1440, Height: 900}, 1, native, []Mode{at(1440, 900, 59)}, at(1440, 900, 59)},
		"exact rate over close": {display.Size{Width: 1440, Height: 900}, 1, native, []Mode{at(1440, 900, 59), at(1440, 900, 60)}, at(1440, 900, 60)},
		"interlaced":            {display.Size{Width: 1440, Height: 900}, 1, native, []Mode{{Width: 1440, Height: 900, Hertz: 60, Depth: 32, Interlaced: true}}, native},
		"fewer colours":         {display.Size{Width: 1440, Height: 900}, 1, native, []Mode{{Width: 1440, Height: 900, Hertz: 60, Depth: 16}}, native},
		"turned":                {display.Size{Width: 900, Height: 1440}, 1, native, []Mode{{Width: 900, Height: 1440, Hertz: 60, Depth: 32, QuarterTurns: 1}}, native},
	} {
		chosen := test.original
		if options := better(pixels(test.viewport, test.scale, test.original), chosen, test.original, test.offered); len(options) > 0 {
			chosen = options[0]
		}
		if chosen != test.want {
			t.Errorf("%s: chose %v, want %v", name, chosen, test.want)
		}
	}
}

func TestAnOddDesktopMovesToAStandardSize(t *testing.T) {
	odd := at(2560, 1661, 60)
	offered := append([]Mode{
		at(1768, 992, 60), at(1920, 970, 60), at(1920, 1000, 60), at(1920, 1200, 60), at(2048, 1152, 60),
		at(2560, 1440, 60), at(2560, 1600, 60), odd,
	}, usual...)
	for name, test := range map[string]struct {
		viewport display.Size
		scale    float64
		want     Mode
	}{
		"full screen":              {display.Size{Width: 1920, Height: 1080}, 1, at(1920, 1080, 60)},
		"browser window":           {display.Size{Width: 1920, Height: 970}, 1, at(1920, 1080, 60)},
		"large full screen":        {display.Size{Width: 2560, Height: 1440}, 1, at(2560, 1440, 60)},
		"large browser window":     {display.Size{Width: 2560, Height: 1300}, 1, at(2560, 1440, 60)},
		"scaled browser window":    {display.Size{Width: 1920, Height: 970}, 1.5, at(2560, 1440, 60)},
		"slightly taller":          {display.Size{Width: 1920, Height: 1200}, 1, at(1920, 1200, 60)},
		"large and taller":         {display.Size{Width: 2560, Height: 1600}, 1, at(2560, 1600, 60)},
		"small window":             {display.Size{Width: 1000, Height: 500}, 1, at(1600, 900, 60)},
		"upright phone":            {display.Size{Width: 390, Height: 844}, 1, at(1600, 900, 60)},
		"the same phone, sideways": {display.Size{Width: 844, Height: 390}, 1, at(1600, 900, 60)},
	} {
		options := better(pixels(test.viewport, test.scale, odd), odd, odd, offered)
		if len(options) == 0 || options[0] != test.want {
			t.Errorf("%s: would choose %v, want %v", name, options, test.want)
		}
	}
	scaled := pixels(display.Size{Width: 1920, Height: 970}, 1.5, odd)
	if options := better(scaled, odd, odd, []Mode{at(1920, 1080, 60), odd}); len(options) == 0 || options[0] != at(1920, 1080, 60) {
		t.Errorf("would keep the odd shape instead of a smaller standard size: %v", options)
	}
}

func TestTheRefreshRateMayChangeButNotBecomeChoppy(t *testing.T) {
	for name, test := range map[string]struct {
		original int
		offered  []int
		want     int
	}{
		"kept when possible":     {144, []int{60, 120, 144, 165}, 144},
		"the closest otherwise":  {144, []int{60, 120}, 120},
		"down to 60":             {144, []int{30, 50, 60}, 60},
		"never below 60":         {144, []int{30, 50}, 0},
		"above a slow original":  {30, []int{24, 60}, 60},
		"the driver's own rate":  {1, []int{1}, 1},
		"from an unknown rate":   {0, []int{60}, 60},
		"not to an unknown rate": {60, []int{0, 1}, 0},
	} {
		original := at(2560, 1661, test.original)
		var offered []Mode
		for _, hertz := range test.offered {
			offered = append(offered, at(1920, 1080, hertz))
		}
		var chosen int
		if options := better(pixels(sameSize, 1, original), original, original, offered); len(options) > 0 {
			chosen = options[0].Hertz
		}
		if chosen != test.want {
			t.Errorf("%s: chose %d Hz, want %d Hz", name, chosen, test.want)
		}
	}
}

func TestAnUprightDisplayStaysUpright(t *testing.T) {
	upright := func(width, height int) Mode {
		mode := at(width, height, 60)
		mode.QuarterTurns = 1
		return mode
	}
	original := upright(1661, 2560)
	options := better(pixels(sameSize, 1, original), original, original, []Mode{upright(1080, 1920), native, original})
	if len(options) == 0 || options[0] != upright(1080, 1920) {
		t.Errorf("chose %v", options)
	}
}

func TestASmallImprovementIsNotWorthAChange(t *testing.T) {
	wanted := pixels(display.Size{Width: 1500, Height: 900}, 1, native)
	if options := better(wanted, at(1440, 900, 60), native, usual); len(options) > 0 {
		t.Errorf("would change to %v", options[0])
	}
	if options := better(pixels(sameSize, 1, native), at(1440, 900, 60), native, nil); len(options) != 1 || options[0] != native {
		t.Errorf("would not go back to the original: %v", options)
	}
}
