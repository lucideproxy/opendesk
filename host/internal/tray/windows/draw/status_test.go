package draw

import (
	"image/color"
	"slices"
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/tray/panel"
)

var testColors = StatusColors{Mark: 0x111111, Good: 0x22aa22, Warn: 0xddaa00}

func TestTheSmallIconIsTheBrandMark(t *testing.T) {
	picture, pixels := brandPicture(t, "trayTemplate.png"), StatusIcon(16, panel.Signal{}, testColors)
	for index, pixel := range pixels {
		shown := color.NRGBAModel.Convert(picture.At(index%16, index/16)).(color.NRGBA).A > 0
		if shown != (pixel != 0) {
			t.Errorf("%d,%d differs from the brand's icon", index%16, index/16)
		}
	}
}

func TestEverySizeIsDrawnOnWholePixels(t *testing.T) {
	for size, want := range map[int]struct{ grid, times int }{
		16: {16, 1}, 20: {20, 1}, 24: {24, 1}, 28: {24, 1}, 32: {16, 2}, 36: {16, 2}, 40: {20, 2}, 48: {16, 3}, 64: {16, 4},
	} {
		drawn, times := gridFor(size)
		if drawn.size() != want.grid || times != want.times {
			t.Errorf("%d pixels take grid %d %d times", size, drawn.size(), times)
		}
	}
	for _, drawn := range grids {
		for _, rows := range [][]string{drawn.mark, drawn.person.rows, drawn.alert.rows} {
			for _, row := range rows {
				if len(row) != len(rows[0]) {
					t.Errorf("grid %d has rows of different lengths", drawn.size())
				}
			}
		}
		for _, shown := range []badge{drawn.person, drawn.alert} {
			if shown.left+len(shown.rows[0]) > drawn.size() {
				t.Errorf("a badge leaves the %d pixel grid", drawn.size())
			}
		}
	}
}

func colorsIn(pixels []uint32) []uint32 {
	var found []uint32
	for _, pixel := range pixels {
		if pixel != 0 && !slices.Contains(found, pixel) {
			found = append(found, pixel)
		}
	}
	slices.Sort(found)
	return found
}

func TestEveryStateLooksDifferent(t *testing.T) {
	const mark, faded, good, warn = 0xff111111, 0x80111111, 0xff22aa22, 0xffddaa00
	for size := 16; size <= 64; size += 4 {
		var seen [][]uint32
		for _, test := range []struct {
			signal panel.Signal
			want   []uint32
		}{
			{panel.Signal{}, []uint32{mark}},
			{panel.Signal{Dimmed: true}, []uint32{faded}},
			{panel.Signal{Kind: panel.SignalConnected}, []uint32{mark, good}},
			{panel.Signal{Kind: panel.SignalConnected, NewAccess: true}, []uint32{mark, warn}},
			{panel.Signal{Kind: panel.SignalAttention}, []uint32{mark, warn}},
		} {
			pixels := StatusIcon(size, test.signal, testColors)
			if got := colorsIn(pixels); !slices.Equal(got, test.want) {
				t.Errorf("%d pixels, %+v uses %08x", size, test.signal, got)
			}
			if slices.ContainsFunc(seen, func(other []uint32) bool { return slices.Equal(other, pixels) }) {
				t.Errorf("%d pixels, %+v looks like another state", size, test.signal)
			}
			seen = append(seen, pixels)
		}
		attention := StatusIcon(size, panel.Signal{Kind: panel.SignalAttention}, testColors)
		if !slices.Equal(attention, StatusIcon(size, panel.Signal{NewAccess: true}, testColors)) {
			t.Errorf("%d pixels: new access doesn't ask for attention", size)
		}
	}
}
