package mediatest

import (
	"bytes"
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/media"
)

const (
	ProfileBaseline       = 66
	ProfileHigh           = 100
	ConstrainedBaseline   = 0x40
	extendedAspectRatio   = 255
	macroblockSide        = 16
	timingBits            = 65
	hrdParameterFixedBits = 20
)

type SequenceParameters struct {
	Profile     int
	Constraints int
	Size        media.Size
	References  int
	Color       ColorLabel
	Reordering  *Reordering
}

type ColorLabel struct{ FullRange, Primaries, Transfer, Matrix int }

type Reordering struct{ Reordered, Buffered int }

type bitReader struct {
	t        *testing.T
	data     []byte
	position int
}

func (r *bitReader) bits(count int) int {
	r.t.Helper()
	value := 0
	for range count {
		if r.position >= len(r.data)*8 {
			r.t.Fatal("sequence parameter set ended early")
		}
		value = value<<1 | int(r.data[r.position/8]>>(7-r.position%8)&1)
		r.position++
	}
	return value
}

func (r *bitReader) flag() bool {
	r.t.Helper()
	return r.bits(1) == 1
}

func (r *bitReader) golomb() int {
	r.t.Helper()
	zeros := 0
	for !r.flag() {
		zeros++
	}
	return 1<<zeros - 1 + r.bits(zeros)
}

func ParseSequenceParameters(t *testing.T, unit []byte) SequenceParameters {
	t.Helper()
	payload := bytes.ReplaceAll(unit[1:], []byte{0, 0, 3}, []byte{0, 0})
	reader := &bitReader{t: t, data: payload}
	parsed := SequenceParameters{Profile: reader.bits(8), Constraints: reader.bits(8)}
	reader.bits(8)
	reader.golomb()
	if parsed.Profile == ProfileHigh {
		if format := reader.golomb(); format != 1 {
			t.Fatalf("chroma format is %d, want 4:2:0", format)
		}
		reader.golomb()
		reader.golomb()
		reader.bits(1)
		if reader.flag() {
			t.Fatal("unexpected scaling matrix")
		}
	}
	reader.golomb()
	switch reader.golomb() {
	case 0:
		reader.golomb()
	case 1:
		t.Fatal("unexpected picture order count type")
	}
	parsed.References = reader.golomb()
	reader.bits(1)
	parsed.Size = parsePictureSize(reader)
	if reader.flag() {
		parseUsability(reader, &parsed)
	}
	return parsed
}

func parsePictureSize(reader *bitReader) media.Size {
	reader.t.Helper()
	width := (reader.golomb() + 1) * macroblockSide
	height := (reader.golomb() + 1) * macroblockSide
	if !reader.flag() {
		reader.t.Fatal("unexpected interlaced stream")
	}
	reader.bits(1)
	if reader.flag() {
		left, right, top, bottom := reader.golomb(), reader.golomb(), reader.golomb(), reader.golomb()
		width -= 2 * (left + right)
		height -= 2 * (top + bottom)
	}
	return media.Size{Width: width, Height: height}
}

func parseUsability(reader *bitReader, parsed *SequenceParameters) {
	reader.t.Helper()
	if reader.flag() && reader.bits(8) == extendedAspectRatio {
		reader.bits(32)
	}
	if reader.flag() {
		reader.bits(1)
	}
	if reader.flag() {
		reader.bits(3)
		parsed.Color.FullRange = reader.bits(1)
		if reader.flag() {
			parsed.Color.Primaries, parsed.Color.Transfer, parsed.Color.Matrix = reader.bits(8), reader.bits(8), reader.bits(8)
		}
	}
	if reader.flag() {
		reader.golomb()
		reader.golomb()
	}
	if reader.flag() {
		reader.bits(timingBits)
	}
	hasNetworkBuffer := skipBufferModel(reader)
	hasVideoBuffer := skipBufferModel(reader)
	if hasNetworkBuffer || hasVideoBuffer {
		reader.bits(1)
	}
	reader.bits(1)
	if reader.flag() {
		parsed.Reordering = parseReordering(reader)
	}
}

func skipBufferModel(reader *bitReader) bool {
	reader.t.Helper()
	if !reader.flag() {
		return false
	}
	rates := reader.golomb() + 1
	reader.bits(8)
	for range rates {
		reader.golomb()
		reader.golomb()
		reader.bits(1)
	}
	reader.bits(hrdParameterFixedBits)
	return true
}

func parseReordering(reader *bitReader) *Reordering {
	reader.t.Helper()
	reader.bits(1)
	for range 4 {
		reader.golomb()
	}
	return &Reordering{Reordered: reader.golomb(), Buffered: reader.golomb()}
}
