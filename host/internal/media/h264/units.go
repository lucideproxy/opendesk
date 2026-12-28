package h264

import "bytes"

const (
	typeMask     = 0x1f
	typeSlice    = 1
	typeKeyframe = 5
	typeSequence = 7
	typePicture  = 8
)

var (
	shortStartCode = []byte{0, 0, 1}
	startCode      = []byte{0, 0, 0, 1}
)

func split(stream []byte) [][]byte {
	var units [][]byte
	begin := bytes.Index(stream, shortStartCode)
	for begin >= 0 {
		stream = stream[begin+len(shortStartCode):]
		begin = bytes.Index(stream, shortStartCode)
		unit := stream
		if begin >= 0 {
			unit = stream[:begin]
		}
		if unit = bytes.TrimRight(unit, "\x00"); len(unit) > 0 {
			units = append(units, unit)
		}
	}
	return units
}

func join(units [][]byte) []byte {
	length := 0
	for _, unit := range units {
		length += len(startCode) + len(unit)
	}
	joined := make([]byte, 0, length)
	for _, unit := range units {
		joined = append(joined, startCode...)
		joined = append(joined, unit...)
	}
	return joined
}

func kindOf(unit []byte) byte { return unit[0] & typeMask }
