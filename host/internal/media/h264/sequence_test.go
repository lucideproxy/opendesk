package h264

import (
	"bytes"
	"math/rand/v2"
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/media"
)

func geometryOf(t *testing.T, unit []byte) geometry {
	t.Helper()
	payload := unescape(unit)
	shape, err := readGeometry(&bitReader{data: payload, position: 8 * headerLength}, payload[1])
	if err != nil {
		t.Fatal(err)
	}
	return shape
}

func sequenceWithScalingLists() []byte {
	writer := &bitWriter{data: []byte{0x67, profileHigh, 0, 40}, length: 8 * headerLength}
	writer.unsigned(0)
	writer.unsigned(1)
	writer.unsigned(0)
	writer.unsigned(0)
	writer.flag(false)
	writer.flag(true)
	for index := range scalingLists {
		present := index == 0 || index == 6 || index == 7
		writer.flag(present)
		switch index {
		case 0:
			for range 16 {
				writer.unsigned(3)
			}
		case 6:
			writer.unsigned(16)
		case 7:
			writer.unsigned(1)
			for range 63 {
				writer.unsigned(0)
			}
		}
	}
	writer.unsigned(4)
	writer.unsigned(1)
	writer.flag(false)
	writer.unsigned(7)
	writer.unsigned(8)
	writer.unsigned(2)
	writer.unsigned(9)
	writer.unsigned(10)
	writer.unsigned(2)
	writer.flag(false)
	writer.unsigned(79)
	writer.unsigned(44)
	writer.flag(true)
	writer.flag(true)
	writer.flag(false)
	writer.flag(false)
	return escape(writer.finish())
}

func TestGeometryIsFoundBehindOptionalFields(t *testing.T) {
	interlaced := "6764003eacd94078044fdc20000003002000000f13e3c7b2c0"
	cases := map[string]struct {
		unit   []byte
		wanted geometry
	}{
		"interlaced":                        {decoded(t, interlaced), geometry{coded: media.Size{Width: 1920, Height: 1088}, references: 4}},
		"scaling lists and cyclic ordering": {sequenceWithScalingLists(), geometry{coded: media.Size{Width: 1280, Height: 720}, progressive: true, references: 2}},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			if got := geometryOf(t, test.unit); got != test.wanted {
				t.Fatalf("got %+v, want %+v", got, test.wanted)
			}
			size := media.Size{Width: test.wanted.coded.Width - 6, Height: test.wanted.coded.Height - 8}
			rewritten, err := rewriteSequence(test.unit, size, media.ProfileHigh)
			if err != nil {
				t.Fatal(err)
			}
			if got := geometryOf(t, rewritten); got != test.wanted {
				t.Fatalf("rewritten to %+v, want %+v", got, test.wanted)
			}
		})
	}
}

func TestEscapedPayloadsNeverContainStartCodes(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	for range 2000 {
		payload := make([]byte, 1+random.IntN(40))
		for index := range payload {
			payload[index] = byte(random.IntN(5))
		}
		payload[len(payload)-1] = 0x80
		escaped := escape(payload)
		for _, forbidden := range [][]byte{{0, 0, 0}, {0, 0, 1}, {0, 0, 2}} {
			if bytes.Contains(escaped, forbidden) {
				t.Fatalf("%x escapes to %x", payload, escaped)
			}
		}
		if got := unescape(escaped); !bytes.Equal(got, payload) {
			t.Fatalf("%x became %x", payload, got)
		}
	}
}
