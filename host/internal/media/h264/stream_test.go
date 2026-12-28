package h264

import (
	"bytes"
	"encoding/hex"
	"errors"
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/mediatest"
)

const (
	highSequence     = "6764002aacd940780227e584000003000400000301e23c60c658"
	highPicture      = "68ebe3cb22c0"
	mainSequence     = "674d4020eca02802dd08000003000800000303c478c18cb0"
	baselineSequence = "6742c01fd900a02ff961000003000100000300788f183248"
	baselinePicture  = "68cb83cb20"
	foreignSequence  = "67640032acd94078025effc00140019b81010320000003002000000f0c4c001e848003d09c9a700f183196"
	foreignPicture   = "68ebecb22c"

	accessUnitDelimiter = "0910"
	additionalInfo      = "060520"
	filler              = "0cffffff80"
	keyframeSlice       = "658884000af2"
	secondSlice         = "650123884a"
	deltaSlice          = "419a246c41"
)

func decoded(t *testing.T, text string) []byte {
	t.Helper()
	data, err := hex.DecodeString(text)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func encodedAs(t *testing.T, separator []byte, units ...string) []byte {
	t.Helper()
	var stream []byte
	for _, unit := range units {
		stream = append(append(stream, separator...), decoded(t, unit)...)
	}
	return stream
}

func noHeader() ([]byte, error) {
	return nil, errors.New("unexpected request for the stream description")
}

func mustConvert(t *testing.T, stream *Stream, encoded []byte) ([]byte, bool) {
	t.Helper()
	data, keyframe, err := stream.AccessUnit(encoded)
	if err != nil {
		t.Fatal(err)
	}
	return data, keyframe
}

func TestKeyframesDescribeTheStreamForBrowsers(t *testing.T) {
	cases := map[string]struct {
		sequence, picture string
		size              media.Size
		profile           media.Profile
		wanted            int
		references        int
	}{
		"high":                          {highSequence, highPicture, media.Size{Width: 1920, Height: 1080}, media.ProfileHigh, mediatest.ProfileHigh, 4},
		"main instead of high":          {mainSequence, highPicture, media.Size{Width: 1280, Height: 720}, media.ProfileHigh, 77, 4},
		"baseline":                      {baselineSequence, baselinePicture, media.Size{Width: 640, Height: 360}, media.ProfileBaseline, mediatest.ProfileBaseline, 3},
		"baseline instead of high":      {baselineSequence, baselinePicture, media.Size{Width: 640, Height: 360}, media.ProfileHigh, mediatest.ProfileBaseline, 3},
		"foreign colours and buffering": {foreignSequence, foreignPicture, media.Size{Width: 1920, Height: 1200}, media.ProfileHigh, mediatest.ProfileHigh, 4},
		"padding the encoder left in":   {highSequence, highPicture, media.Size{Width: 1910, Height: 1074}, media.ProfileHigh, mediatest.ProfileHigh, 4},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			stream := NewStream(test.size, test.profile, noHeader)
			data, keyframe := mustConvert(t, stream, encodedAs(t, startCode, test.sequence, test.picture, keyframeSlice))
			parsed := mediatest.AssertKeyframe(t, media.Frame{Data: data, Keyframe: keyframe})
			if parsed.Profile != test.wanted || parsed.Size != test.size || parsed.References != test.references {
				t.Fatalf("described as %+v", parsed)
			}
			if wanted := (mediatest.ColorLabel{Primaries: 1, Transfer: 13, Matrix: 1}); parsed.Color != wanted {
				t.Fatalf("colours are labelled %+v, want %+v", parsed.Color, wanted)
			}
			if wanted := (mediatest.Reordering{Buffered: test.references}); parsed.Reordering == nil || *parsed.Reordering != wanted {
				t.Fatalf("decoders may buffer %+v, want %+v", parsed.Reordering, wanted)
			}
		})
	}
}

func TestBaselineIsMarkedAsConstrained(t *testing.T) {
	sequence := decoded(t, baselineSequence)
	sequence[2] = 0
	stream := NewStream(media.Size{Width: 640, Height: 360}, media.ProfileBaseline, noHeader)
	data, _ := mustConvert(t, stream, join([][]byte{sequence, decoded(t, baselinePicture), decoded(t, keyframeSlice)}))
	parsed := mediatest.ParseSequenceParameters(t, mediatest.SplitUnits(data)[0])
	if parsed.Constraints&mediatest.ConstrainedBaseline == 0 {
		t.Fatalf("constraints are %#x, want constrained baseline", parsed.Constraints)
	}
}

func TestOnlyPicturesAndTheirDescriptionAreSent(t *testing.T) {
	stream := NewStream(media.Size{Width: 1920, Height: 1080}, media.ProfileHigh, noHeader)
	encoded := encodedAs(t, shortStartCode, accessUnitDelimiter, highSequence, highPicture, additionalInfo, keyframeSlice, secondSlice, filler)
	data, keyframe := mustConvert(t, stream, append(encoded, 0, 0, 0))
	units := mediatest.SplitUnits(data)
	if !keyframe || len(units) != 4 {
		t.Fatalf("got %d units, want a description, picture parameters and two slices", len(units))
	}
	if !bytes.Equal(units[2], decoded(t, keyframeSlice)) || !bytes.Equal(units[3], decoded(t, secondSlice)) {
		t.Fatalf("slices changed: %x", units[2:])
	}
	data, keyframe = mustConvert(t, stream, encodedAs(t, shortStartCode, accessUnitDelimiter, deltaSlice, filler))
	if keyframe || !bytes.Equal(data, encodedAs(t, startCode, deltaSlice)) {
		t.Fatalf("got %x for an ordinary picture", data)
	}
}

func TestEveryKeyframeCarriesTheDescription(t *testing.T) {
	stream := NewStream(media.Size{Width: 1920, Height: 1080}, media.ProfileHigh, noHeader)
	first, _ := mustConvert(t, stream, encodedAs(t, startCode, highSequence, highPicture, keyframeSlice))
	later, keyframe := mustConvert(t, stream, encodedAs(t, startCode, keyframeSlice))
	if !keyframe || !bytes.Equal(first, later) {
		t.Fatalf("a later keyframe is %x, want %x", later, first)
	}
}

func TestDescriptionComesFromTheHeaderWhenTheEncoderLeavesItOut(t *testing.T) {
	asked := 0
	header := encodedAs(t, startCode, highSequence, highPicture)
	stream := NewStream(media.Size{Width: 1920, Height: 1080}, media.ProfileHigh, func() ([]byte, error) {
		asked++
		return header, nil
	})
	for range 2 {
		data, keyframe := mustConvert(t, stream, encodedAs(t, startCode, keyframeSlice))
		mediatest.AssertKeyframe(t, media.Frame{Data: data, Keyframe: keyframe})
	}
	if asked != 1 {
		t.Fatalf("asked for the header %d times, want once", asked)
	}
}

func TestChangedParametersTravelWithThePictureThatNeedsThem(t *testing.T) {
	stream := NewStream(media.Size{Width: 1920, Height: 1080}, media.ProfileHigh, noHeader)
	mustConvert(t, stream, encodedAs(t, startCode, highSequence, highPicture, keyframeSlice))
	repeated, _ := mustConvert(t, stream, encodedAs(t, startCode, highSequence, highPicture, deltaSlice))
	if !bytes.Equal(repeated, encodedAs(t, startCode, deltaSlice)) {
		t.Fatalf("repeated parameters were sent again: %x", repeated)
	}
	changed, keyframe := mustConvert(t, stream, encodedAs(t, startCode, foreignPicture, deltaSlice))
	units := mediatest.SplitUnits(changed)
	if keyframe || len(units) != 3 || !bytes.Equal(units[1], decoded(t, foreignPicture)) {
		t.Fatalf("changed parameters are missing: %x", changed)
	}
}

func TestUnusableStreamsAreRefused(t *testing.T) {
	full := media.Size{Width: 1920, Height: 1080}
	empty := func() ([]byte, error) { return nil, nil }
	cases := map[string]struct {
		size    media.Size
		profile media.Profile
		header  func() ([]byte, error)
		encoded []byte
		wanted  error
	}{
		"high instead of baseline": {full, media.ProfileBaseline, noHeader, encodedAs(t, startCode, highSequence, highPicture, keyframeSlice), errWrongProfile},
		"smaller than wanted":      {media.Size{Width: 1936, Height: 1080}, media.ProfileHigh, noHeader, encodedAs(t, startCode, highSequence, highPicture, keyframeSlice), errWrongSize},
		"odd size":                 {media.Size{Width: 1919, Height: 1080}, media.ProfileHigh, noHeader, encodedAs(t, startCode, highSequence, highPicture, keyframeSlice), errWrongSize},
		"cut short":                {full, media.ProfileHigh, noHeader, encodedAs(t, startCode, "6764002aac", highPicture, keyframeSlice), errShortSequence},
		"never described":          {full, media.ProfileHigh, empty, encodedAs(t, startCode, keyframeSlice), errNoParameters},
		"no start codes":           {full, media.ProfileHigh, noHeader, []byte{0, 0, 0, 6, 0x65, 0x88}, errNoUnits},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			_, _, err := NewStream(test.size, test.profile, test.header).AccessUnit(test.encoded)
			if !errors.Is(err, test.wanted) {
				t.Fatalf("got %v, want %v", err, test.wanted)
			}
		})
	}
}

func TestNothingEncodedStaysNothing(t *testing.T) {
	data, keyframe := mustConvert(t, NewStream(media.Size{Width: 1920, Height: 1080}, media.ProfileHigh, noHeader), nil)
	if len(data) != 0 || keyframe {
		t.Fatalf("got %x for a dropped picture", data)
	}
}

func FuzzAccessUnit(f *testing.F) {
	for _, sequence := range []string{highSequence, mainSequence, baselineSequence, foreignSequence} {
		data, err := hex.DecodeString(sequence)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(join([][]byte{data, {0x68, 0xeb}, {0x65, 0x88}}))
	}
	f.Fuzz(func(_ *testing.T, encoded []byte) {
		header := func() ([]byte, error) { return encoded, nil }
		_, _, _ = NewStream(media.Size{Width: 640, Height: 360}, media.ProfileHigh, header).AccessUnit(encoded)
	})
}
