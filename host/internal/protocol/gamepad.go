package protocol

import (
	"encoding/binary"
	"errors"
	"math"

	"github.com/lucideproxy/opendesk/host/internal/protocol/fields"
)

const (
	gamepadKind    = 3
	gamepadLength  = 19
	gamepadButtons = 0x3ff3f
	stickRange     = math.MaxInt16
)

var ErrGamepadPacket = errors.New("malformed gamepad packet")

type GamepadLayout string

const (
	GamepadOff         GamepadLayout = "off"
	GamepadXbox        GamepadLayout = "xbox"
	GamepadPlayStation GamepadLayout = "playstation"
)

type GamepadStatusCode string

const (
	GamepadReady         GamepadStatusCode = "ready"
	GamepadDriverMissing GamepadStatusCode = "driver-missing"
	GamepadUnsupported   GamepadStatusCode = "unsupported"
	GamepadFailed        GamepadStatusCode = "failed"
)

type Gamepad struct {
	Layout   GamepadLayout `json:"layout"`
	Sequence uint32        `json:"sequence"`
}

type GamepadStatus struct {
	Layout GamepadLayout     `json:"layout"`
	Status GamepadStatusCode `json:"status"`
}

type GamepadState struct {
	Buttons      uint32
	LeftTrigger  uint8
	RightTrigger uint8
	LeftX        int16
	LeftY        int16
	RightX       int16
	RightY       int16
}

type GamepadPacket struct {
	Sequence uint32
	GamepadState
}

func (Gamepad) Type() string       { return "gamepad" }
func (GamepadStatus) Type() string { return "gamepad" }

func parseGamepad(r *fields.Reader) Message {
	return Gamepad{
		Layout:   fields.OneOf(r, "layout", GamepadXbox, GamepadPlayStation, GamepadOff),
		Sequence: uint32(r.Integer("sequence", 0, math.MaxUint32)),
	}
}

func parseGamepadStatus(r *fields.Reader) Message {
	return GamepadStatus{
		Layout: fields.OneOf(r, "layout", GamepadXbox, GamepadPlayStation),
		Status: fields.OneOf(r, "status", GamepadReady, GamepadDriverMissing, GamepadUnsupported, GamepadFailed),
	}
}

func IsGamepadPacket(data []byte) bool { return len(data) > 0 && data[0] == gamepadKind }

func (p GamepadPacket) Encode() []byte {
	data := binary.LittleEndian.AppendUint32([]byte{gamepadKind}, p.Sequence)
	data = binary.LittleEndian.AppendUint32(data, p.Buttons)
	data = append(data, p.LeftTrigger, p.RightTrigger)
	for _, axis := range []int16{p.LeftX, p.LeftY, p.RightX, p.RightY} {
		data = binary.LittleEndian.AppendUint16(data, uint16(axis))
	}
	return data
}

func DecodeGamepad(data []byte) (GamepadPacket, error) {
	if len(data) != gamepadLength || !IsGamepadPacket(data) {
		return GamepadPacket{}, ErrGamepadPacket
	}
	axis := func(offset int) int16 { return int16(binary.LittleEndian.Uint16(data[offset:])) }
	packet := GamepadPacket{
		Sequence: binary.LittleEndian.Uint32(data[1:]),
		GamepadState: GamepadState{
			Buttons:     binary.LittleEndian.Uint32(data[5:]),
			LeftTrigger: data[9], RightTrigger: data[10],
			LeftX: axis(11), LeftY: axis(13), RightX: axis(15), RightY: axis(17),
		},
	}
	lowest := min(packet.LeftX, packet.LeftY, packet.RightX, packet.RightY)
	if packet.Buttons&^gamepadButtons != 0 || lowest < -stickRange {
		return GamepadPacket{}, ErrGamepadPacket
	}
	return packet, nil
}
