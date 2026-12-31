package vigem

import (
	"encoding/binary"
	"math"

	"github.com/lucideproxy/opendesk/host/internal/gamepad"
)

type mapping struct {
	button uint32
	bit    uint16
}

var xboxButtons = []mapping{
	{gamepad.ButtonUp, 1 << 0},
	{gamepad.ButtonDown, 1 << 1},
	{gamepad.ButtonLeft, 1 << 2},
	{gamepad.ButtonRight, 1 << 3},
	{gamepad.ButtonStart, 1 << 4},
	{gamepad.ButtonSelect, 1 << 5},
	{gamepad.ButtonLeftStick, 1 << 6},
	{gamepad.ButtonRightStick, 1 << 7},
	{gamepad.ButtonLeftShoulder, 1 << 8},
	{gamepad.ButtonRightShoulder, 1 << 9},
	{gamepad.ButtonHome, 1 << 10},
	{gamepad.ButtonSouth, 1 << 12},
	{gamepad.ButtonEast, 1 << 13},
	{gamepad.ButtonWest, 1 << 14},
	{gamepad.ButtonNorth, 1 << 15},
}

var playStationButtons = []mapping{
	{gamepad.ButtonWest, 1 << 4},
	{gamepad.ButtonSouth, 1 << 5},
	{gamepad.ButtonEast, 1 << 6},
	{gamepad.ButtonNorth, 1 << 7},
	{gamepad.ButtonLeftShoulder, 1 << 8},
	{gamepad.ButtonRightShoulder, 1 << 9},
	{gamepad.ButtonSelect, 1 << 12},
	{gamepad.ButtonStart, 1 << 13},
	{gamepad.ButtonLeftStick, 1 << 14},
	{gamepad.ButtonRightStick, 1 << 15},
}

const (
	leftTriggerPulled  = 1 << 10
	rightTriggerPulled = 1 << 11
	homePressed        = 1 << 0
	touchpadPressed    = 1 << 1
	hatCentered        = 8
	paddingLength      = 3
)

var hatDirections = [3][3]uint16{
	{7, 0, 1},
	{6, hatCentered, 2},
	{5, 4, 3},
}

func translate(buttons uint32, table []mapping) uint16 {
	var bits uint16
	for _, entry := range table {
		if buttons&entry.button != 0 {
			bits |= entry.bit
		}
	}
	return bits
}

func xboxReport(state gamepad.State) []byte {
	report := binary.LittleEndian.AppendUint16(nil, translate(state.Buttons, xboxButtons))
	report = append(report, state.LeftTrigger, state.RightTrigger)
	for _, axis := range []int16{state.LeftX, upwards(state.LeftY), state.RightX, upwards(state.RightY)} {
		report = binary.LittleEndian.AppendUint16(report, uint16(axis))
	}
	return report
}

func playStationReport(state gamepad.State) []byte {
	report := []byte{stickByte(state.LeftX), stickByte(state.LeftY), stickByte(state.RightX), stickByte(state.RightY)}
	buttons := translate(state.Buttons, playStationButtons) | hat(state.Buttons)
	if state.LeftTrigger > 0 {
		buttons |= leftTriggerPulled
	}
	if state.RightTrigger > 0 {
		buttons |= rightTriggerPulled
	}
	var special byte
	if state.Buttons&gamepad.ButtonHome != 0 {
		special |= homePressed
	}
	if state.Buttons&gamepad.ButtonTouchpad != 0 {
		special |= touchpadPressed
	}
	report = binary.LittleEndian.AppendUint16(report, buttons)
	report = append(report, special, state.LeftTrigger, state.RightTrigger)
	return append(report, make([]byte, paddingLength)...)
}

func upwards(axis int16) int16 { return -max(axis, -math.MaxInt16) }

func stickByte(axis int16) byte { return byte((int(axis) - math.MinInt16) >> 8) }

func hat(buttons uint32) uint16 {
	row, column := 1, 1
	if buttons&gamepad.ButtonUp != 0 {
		row--
	}
	if buttons&gamepad.ButtonDown != 0 {
		row++
	}
	if buttons&gamepad.ButtonLeft != 0 {
		column--
	}
	if buttons&gamepad.ButtonRight != 0 {
		column++
	}
	return hatDirections[row][column]
}
