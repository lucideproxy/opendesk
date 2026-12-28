package mediatest

import (
	"bytes"
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/media"
)

const (
	unitTypeMask     = 0x1f
	unitTypeIDR      = 5
	unitTypeSequence = 7
	unitTypePicture  = 8
)

var startCode = []byte{0, 0, 0, 1}

func SplitUnits(accessUnit []byte) [][]byte {
	var units [][]byte
	for unit := range bytes.SplitSeq(accessUnit, startCode) {
		if len(unit) > 0 {
			units = append(units, unit)
		}
	}
	return units
}

func AssertKeyframe(t *testing.T, frame media.Frame) SequenceParameters {
	t.Helper()
	if !frame.Keyframe {
		t.Fatal("frame is not marked as a keyframe")
	}
	units := SplitUnits(frame.Data)
	if len(units) < 3 || kindOf(units[0]) != unitTypeSequence || kindOf(units[1]) != unitTypePicture {
		t.Fatal("keyframe does not begin with parameter sets")
	}
	if kindOf(units[len(units)-1]) != unitTypeIDR {
		t.Fatal("keyframe has no IDR slice")
	}
	return ParseSequenceParameters(t, units[0])
}

func kindOf(unit []byte) byte { return unit[0] & unitTypeMask }
