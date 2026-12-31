package vigem

import (
	"encoding/binary"
	"encoding/hex"
	"math"
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/gamepad"
)

func TestEveryButtonHasItsOwnXboxBit(t *testing.T) {
	want := map[uint32]uint16{
		gamepad.ButtonSouth: 0x1000, gamepad.ButtonEast: 0x2000, gamepad.ButtonWest: 0x4000, gamepad.ButtonNorth: 0x8000,
		gamepad.ButtonLeftShoulder: 0x100, gamepad.ButtonRightShoulder: 0x200,
		gamepad.ButtonSelect: 0x20, gamepad.ButtonStart: 0x10,
		gamepad.ButtonLeftStick: 0x40, gamepad.ButtonRightStick: 0x80,
		gamepad.ButtonUp: 1, gamepad.ButtonDown: 2, gamepad.ButtonLeft: 4, gamepad.ButtonRight: 8,
		gamepad.ButtonHome: 0x400, gamepad.ButtonTouchpad: 0,
	}
	for button, bit := range want {
		if got := binary.LittleEndian.Uint16(xboxReport(gamepad.State{Buttons: button})); got != bit {
			t.Errorf("button %#x became %#x, want %#x", button, got, bit)
		}
	}
}

func TestXboxSticksPointUp(t *testing.T) {
	for _, axis := range []struct{ given, want int16 }{{0, 0}, {32767, -32767}, {-32767, 32767}, {math.MinInt16, 32767}} {
		report := xboxReport(gamepad.State{LeftY: axis.given, RightY: axis.given})
		for _, offset := range []int{6, 10} {
			if got := int16(binary.LittleEndian.Uint16(report[offset:])); got != axis.want {
				t.Errorf("%d became %d, want %d", axis.given, got, axis.want)
			}
		}
	}
}

func TestPlayStationReports(t *testing.T) {
	cases := map[string]struct {
		state gamepad.State
		want  string
	}{
		"neutral":            {gamepad.State{}, "808080800800000000"},
		"face buttons":       {gamepad.State{Buttons: gamepad.ButtonSouth | gamepad.ButtonNorth}, "80808080a800000000"},
		"square and circle":  {gamepad.State{Buttons: gamepad.ButtonWest | gamepad.ButtonEast}, "808080805800000000"},
		"shoulders":          {gamepad.State{Buttons: gamepad.ButtonLeftShoulder | gamepad.ButtonRightShoulder}, "808080800803000000"},
		"triggers":           {gamepad.State{LeftTrigger: 1, RightTrigger: 255}, "80808080080c0001ff"},
		"share and options":  {gamepad.State{Buttons: gamepad.ButtonSelect | gamepad.ButtonStart}, "808080800830000000"},
		"stick buttons":      {gamepad.State{Buttons: gamepad.ButtonLeftStick | gamepad.ButtonRightStick}, "8080808008c0000000"},
		"home and touchpad":  {gamepad.State{Buttons: gamepad.ButtonHome | gamepad.ButtonTouchpad}, "808080800800030000"},
		"down and right":     {gamepad.State{Buttons: gamepad.ButtonDown | gamepad.ButtonRight}, "808080800300000000"},
		"up":                 {gamepad.State{Buttons: gamepad.ButtonUp}, "808080800000000000"},
		"opposite arrows":    {gamepad.State{Buttons: gamepad.ButtonLeft | gamepad.ButtonRight}, "808080800800000000"},
		"sticks at the ends": {gamepad.State{LeftX: -32767, LeftY: 32767, RightX: 32767, RightY: -32767}, "00ffff000800000000"},
	}
	for name, item := range cases {
		if got := hex.EncodeToString(playStationReport(item.state)); got != item.want+"000000" {
			t.Errorf("%s became %s, want %s", name, got, item.want)
		}
	}
}
