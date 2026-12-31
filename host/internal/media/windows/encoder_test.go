//go:build windows

package windows

import (
	"errors"
	"slices"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/encoding"
	"github.com/lucideproxy/opendesk/host/internal/media/mediatest"
	"github.com/lucideproxy/opendesk/host/internal/media/nv12"
	"github.com/lucideproxy/opendesk/host/internal/media/pipeline"
	"github.com/lucideproxy/opendesk/host/internal/media/surface"
	"github.com/lucideproxy/opendesk/host/internal/media/windows/foundation"
	"github.com/lucideproxy/opendesk/host/internal/media/windows/graphics"
	"github.com/lucideproxy/opendesk/host/internal/win32"
)

const (
	numberKind  = 19
	booleanKind = 11
	booleanTrue = 0xffff

	majorTypeKey      = "48eba18e-f8c9-4687-bf11-0a74c9f96a8f"
	subtypeKey        = "f7e34c9a-42e8-4714-b74b-cb29d72c35e5"
	averageBitrateKey = "20332624-fb0d-4d9e-bd0d-cbf6786c102e"
	frameSizeKey      = "1652c33d-d6b2-4012-b834-72030849a37d"
	frameRateKey      = "c459a2e8-3d2c-4e44-b132-fee5156c7bb0"
	aspectRatioKey    = "c6376a1e-8d0a-4027-be45-6d9a0ad39bb6"
	interlaceKey      = "e2724bb8-e676-4806-b4b2-a8d6efb44ccd"
	profileKey        = "ad76a80b-2d5c-4e0b-b375-64e520137036"

	videoType = "73646976-0000-0010-8000-00aa00389b71"
	nv12Type  = "3231564e-0000-0010-8000-00aa00389b71"
	h264Type  = "34363248-0000-0010-8000-00aa00389b71"
)

var fullHD = pipeline.EncoderSettings{Size: pipeline.PatternSize, FPS: 60, Kbps: 8000, Profile: media.ProfileHigh}

func (f *fakeEncoder) open(vendor uint32, device *graphics.Device, settings pipeline.EncoderSettings) (encoding.Session, error) {
	offered := foundation.Activation{Attributes: foundation.Attributes{Object: f.activation.Pointer()}}
	return (&codec{activation: offered, name: "fake", vendor: vendor, device: device}).Open(settings)
}

func (f *fakeEncoder) mustOpen(t *testing.T, vendor uint32, device *graphics.Device) encoding.Session {
	t.Helper()
	opened, err := f.open(vendor, device, fullHD)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(opened.Close)
	return opened
}

func mustEncode(t *testing.T, session encoding.Session, shown *surface.Surface) media.Frame {
	t.Helper()
	unit, err := session.Encode(shown)
	if err != nil {
		t.Fatal(err)
	}
	return media.Frame{Data: unit.Data, Keyframe: unit.Keyframe}
}

func both(t *testing.T, check func(t *testing.T, asynchronous bool)) {
	t.Helper()
	t.Run("asynchronous", func(t *testing.T) { check(t, true) })
	t.Run("synchronous", func(t *testing.T) { check(t, false) })
}

func TestEncodersAreDrivenByTheBook(t *testing.T) {
	both(t, func(t *testing.T, asynchronous bool) {
		fake := newFakeEncoder(t, asynchronous)
		session, err := fake.open(vendorNone, nil, fullHD)
		if err != nil {
			t.Fatal(err)
		}
		if asynchronous != fake.attributes.IsSet(&unlockKey) {
			t.Fatal("only asynchronous encoders have to be unlocked")
		}
		mediatest.AssertKeyframe(t, mustEncode(t, session, surface.Blank(fullHD.Size)))
		if next := mustEncode(t, session, surface.Blank(fullHD.Size)); next.Keyframe {
			t.Fatal("the second picture is a keyframe")
		}
		session.Close()
		assertSteps(t, fake,
			"activate", "output type", "input type", "input needs", "begin", "start",
			"picture", "picture", "flush", "end", "shut down")
		if last := lastIndex(fake.calls, "set"); last > slices.Index(fake.calls, "output type") {
			t.Fatal("settings arrived after the format, where some encoders ignore them")
		}
	})
}

func assertSteps(t *testing.T, fake *fakeEncoder, want ...string) {
	t.Helper()
	if steps := fake.steps(); !slices.Equal(steps, want) {
		t.Fatalf("the encoder saw %v, want %v", steps, want)
	}
}

func lastIndex(calls []string, wanted string) int {
	for index, call := range slices.Backward(calls) {
		if call == wanted {
			return index
		}
	}
	return -1
}

func TestPicturesArriveCompleteAndInOrder(t *testing.T) {
	both(t, func(t *testing.T, asynchronous bool) {
		fake := newFakeEncoder(t, asynchronous)
		session := fake.mustOpen(t, vendorNone, nil)
		for range 5 {
			mustEncode(t, session, surface.Blank(fullHD.Size))
		}
		if len(fake.inputs) != 5 {
			t.Fatalf("the encoder got %d pictures", len(fake.inputs))
		}
		for index, input := range fake.inputs {
			if input.bytes != nv12.Length(fullHD.Size) {
				t.Fatalf("picture %d has %d bytes, want %d", index, input.bytes, nv12.Length(fullHD.Size))
			}
			if index > 0 && input.at <= fake.inputs[index-1].at {
				t.Fatalf("picture %d is not newer than the one before", index)
			}
		}
	})
}

func TestTheStreamIsDescribedToTheEncoder(t *testing.T) {
	const (
		progressive = 2
		oneToOne    = uint64(1)<<32 | 1
	)
	cases := map[string]struct {
		profile media.Profile
		want    uint32
	}{
		"high":     {media.ProfileHigh, 100},
		"baseline": {media.ProfileBaseline, 66},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			fake := newFakeEncoder(t, true)
			settings := fullHD
			settings.Profile = test.profile
			session, err := fake.open(vendorNone, nil, settings)
			if err != nil {
				t.Fatal(err)
			}
			defer session.Close()
			assertNumbers(t, fake.encodedType, map[string]uint32{
				averageBitrateKey: 8_000_000, interlaceKey: progressive, profileKey: test.want,
			})
			assertNumbers(t, fake.rawType, map[string]uint32{interlaceKey: progressive})
			for _, described := range []foundation.Attributes{fake.encodedType, fake.rawType} {
				assertPairs(t, described, map[string]uint64{
					frameSizeKey: 1920<<32 | 1080, frameRateKey: 60<<32 | 1, aspectRatioKey: oneToOne,
				})
				assertIdentifier(t, described, majorTypeKey, videoType)
			}
			assertIdentifier(t, fake.encodedType, subtypeKey, h264Type)
			assertIdentifier(t, fake.rawType, subtypeKey, nv12Type)
		})
	}
}

func TestEncodersAreTunedForALiveScreen(t *testing.T) {
	always := []codecValue{
		{foundation.SettingRateControl, numberKind, foundation.RateControlConstant},
		{foundation.SettingMeanBitrate, numberKind, 8_000_000},
		{foundation.SettingBufferSize, numberKind, 500_000},
		{foundation.SettingGroupLength, numberKind, longestGroup},
		{foundation.SettingBidirectional, numberKind, 0},
		{foundation.SettingLowLatency, booleanKind, booleanTrue},
		{foundation.SettingArithmeticCode, booleanKind, booleanTrue},
	}
	cases := map[string]struct {
		vendor uint32
		extra  []codecValue
	}{
		"any vendor": {vendorNone, nil},
		"Intel": {vendorIntel, []codecValue{
			{foundation.SettingTemporalLayers, numberKind, 1},
			{foundation.SettingScenario, numberKind, foundation.ScenarioRemoteScreen},
		}},
		"Qualcomm": {vendorQualcomm, []codecValue{
			{foundation.SettingScenario, numberKind, foundation.ScenarioCameraRecord},
		}},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			fake := newFakeEncoder(t, true)
			fake.mustOpen(t, test.vendor, nil)
			want := append(slices.Clone(always), test.extra...)
			for _, setting := range want {
				if !slices.Contains(fake.settings, setting) {
					t.Errorf("the encoder misses %+v", setting)
				}
			}
			if len(fake.settings) != len(want) {
				t.Errorf("the encoder got %d settings, want %d", len(fake.settings), len(want))
			}
		})
	}
}

func TestEncodersMayRefuseSettings(t *testing.T) {
	fake := newFakeEncoder(t, true)
	fake.refusedValues = map[codecValue]bool{
		{foundation.SettingGroupLength, numberKind, longestGroup}:                         true,
		{foundation.SettingRateControl, numberKind, foundation.RateControlConstant}:       true,
		{foundation.SettingLowLatency, booleanKind, booleanTrue}:                          true,
		{foundation.SettingMeanBitrate, numberKind, uint64(fullHD.Kbps) * bitsPerKilobit}: true,
	}
	session := fake.mustOpen(t, vendorNone, nil)
	if !slices.Contains(fake.settings, codecValue{foundation.SettingGroupLength, numberKind, commonLongestGroup}) {
		t.Fatal("no shorter group length was tried")
	}
	mediatest.AssertKeyframe(t, mustEncode(t, session, surface.Blank(fullHD.Size)))
}

func TestKeyframesAndBitratesChangeWhileRunning(t *testing.T) {
	both(t, func(t *testing.T, asynchronous bool) {
		fake := newFakeEncoder(t, asynchronous)
		session := fake.mustOpen(t, vendorNone, nil)
		mustEncode(t, session, surface.Blank(fullHD.Size))
		mustEncode(t, session, surface.Blank(fullHD.Size))
		if err := session.ForceKeyframe(); err != nil {
			t.Fatal(err)
		}
		mediatest.AssertKeyframe(t, mustEncode(t, session, surface.Blank(fullHD.Size)))
		if err := session.SetBitrate(3000); err != nil {
			t.Fatal(err)
		}
		last := fake.settings[len(fake.settings)-3:]
		want := []codecValue{
			{foundation.SettingForceKeyframe, numberKind, 1},
			{foundation.SettingMeanBitrate, numberKind, 3_000_000},
			{foundation.SettingBufferSize, numberKind, 187_500},
		}
		if !slices.Equal(last, want) {
			t.Fatalf("the encoder got %+v, want %+v", last, want)
		}
	})
}

func TestTheStreamDescriptionComesFromTheFormatWhenItIsMissing(t *testing.T) {
	both(t, func(t *testing.T, asynchronous bool) {
		fake := newFakeEncoder(t, asynchronous)
		fake.bareKeyframes = true
		session := fake.mustOpen(t, vendorNone, nil)
		mediatest.AssertKeyframe(t, mustEncode(t, session, surface.Blank(fullHD.Size)))
	})
}

func TestEncodersMayBringTheirOwnSamples(t *testing.T) {
	both(t, func(t *testing.T, asynchronous bool) {
		fake := newFakeEncoder(t, asynchronous)
		fake.ownSamples = true
		session := fake.mustOpen(t, vendorNone, nil)
		for range 3 {
			mustEncode(t, session, surface.Blank(fullHD.Size))
		}
	})
}

func TestEncodersMayChangeTheirFormat(t *testing.T) {
	both(t, func(t *testing.T, asynchronous bool) {
		fake := newFakeEncoder(t, asynchronous)
		fake.formatChanges = 1
		session := fake.mustOpen(t, vendorNone, nil)
		mediatest.AssertKeyframe(t, mustEncode(t, session, surface.Blank(fullHD.Size)))
		offered := slices.Index(fake.calls, "offer")
		if offered < 0 || !slices.Contains(fake.calls[offered:], "output type") {
			t.Fatalf("the new format was not accepted: %v", fake.calls)
		}
	})
}

func TestABusyEncoderGetsThePictureLater(t *testing.T) {
	both(t, func(t *testing.T, asynchronous bool) {
		fake := newFakeEncoder(t, asynchronous)
		fake.refusals = 3
		session := fake.mustOpen(t, vendorNone, nil)
		mediatest.AssertKeyframe(t, mustEncode(t, session, surface.Blank(fullHD.Size)))
	})
}

func TestAFailingEncoderIsReportedAtOnce(t *testing.T) {
	const deviceHung win32.Result = 0x887a0006
	cases := map[string]plannedEvent{
		"with an error event":  {kind: foundation.EventFailed, status: deviceHung},
		"with a failed status": {kind: foundation.EventHaveOutput, status: deviceHung},
	}
	for name, event := range cases {
		t.Run(name, func(t *testing.T) {
			fake := newFakeEncoder(t, true)
			session := fake.mustOpen(t, vendorNone, nil)
			mustEncode(t, session, surface.Blank(fullHD.Size))
			fake.events = append([]plannedEvent{event}, fake.events...)
			started := time.Now()
			if _, err := session.Encode(surface.Blank(fullHD.Size)); !errors.Is(err, deviceHung) {
				t.Fatalf("got %v", err)
			}
			if took := time.Since(started); took > 100*time.Millisecond {
				t.Fatalf("reported after %v", took)
			}
		})
	}
}

func TestHardwareEncodersReadTheTextureItself(t *testing.T) {
	device := openVideoDevice(t)
	size := fullHD.Size
	texture, err := device.NewPicture(size)
	if err != nil {
		t.Fatal(err)
	}
	defer texture.Release()
	pool := newPicturePool(device, size)
	defer pool.close()
	shown := surface.OnDevice(size, &videoPicture{pool: pool, texture: texture}, func() {})
	defer shown.Release()

	fake := newDeviceEncoder(t, true)
	session, err := fake.open(vendorNone, device, fullHD)
	if err != nil {
		t.Fatal(err)
	}
	if fake.manager == nil {
		t.Fatal("the encoder does not know the graphics device")
	}
	for range 2 {
		mustEncode(t, session, shown)
	}
	mustEncode(t, session, surface.Blank(size))
	session.Close()
	if fake.manager != nil {
		t.Fatal("the encoder keeps the graphics device")
	}
	given := []*win32.Object{fake.inputs[0].texture, fake.inputs[1].texture, fake.inputs[2].texture}
	if want := []*win32.Object{texture.Object, texture.Object, nil}; !slices.Equal(given, want) {
		t.Fatalf("the encoder got the textures %v, want %v", given, want)
	}
	for index, input := range fake.inputs {
		if input.bytes < nv12.Length(size) {
			t.Fatalf("picture %d claims to have %d bytes", index, input.bytes)
		}
	}
}

func TestTheCaptureYieldsToEncodersOnItsDevice(t *testing.T) {
	device := openDevice(t)
	longestTurn := func() (turn time.Duration) {
		device.Encoder.Yield(time.Second, func(offered time.Duration) bool {
			turn = offered
			return true
		})
		return turn
	}
	fake := newDeviceEncoder(t, true)
	during := time.Hour
	fake.onPicture = func() { during = longestTurn() }
	session := fake.mustOpen(t, vendorNone, device)
	mustEncode(t, session, surface.Blank(fullHD.Size))
	if during != 0 {
		t.Fatalf("the capture may hold the graphics device for %v while a picture is encoded", during)
	}
	if longestTurn() == 0 {
		t.Fatal("the capture still yields after the picture was encoded")
	}
}

func TestEncodersThatRefuseTheDeviceReadFromMemory(t *testing.T) {
	const refused win32.Result = 0x80070005
	device := openDevice(t)
	fake := newDeviceEncoder(t, true)
	fake.failing = map[string]win32.Result{"manager": refused}
	session := fake.mustOpen(t, vendorNone, device)
	assertReadsFromMemory(t, fake, session)
	assertSteps(t, fake, "activate", "manager", "no manager",
		"output type", "input type", "input needs", "begin", "start", "picture")
}

func newDeviceEncoder(t *testing.T, asynchronous bool) *fakeEncoder {
	t.Helper()
	fake := newFakeEncoder(t, asynchronous)
	if err := fake.attributes.SetNumber(&deviceAwareKey, 1); err != nil {
		t.Fatal(err)
	}
	return fake
}

func assertReadsFromMemory(t *testing.T, fake *fakeEncoder, session encoding.Session) {
	t.Helper()
	if _, onDevice := session.(*deviceSession); onDevice || fake.manager != nil {
		t.Fatal("the encoder still uses the graphics device")
	}
	mustEncode(t, session, surface.Blank(fullHD.Size))
	if got := fake.inputs[0]; got.texture != nil || got.bytes != nv12.Length(fullHD.Size) {
		t.Fatalf("the encoder got %+v", got)
	}
}

func TestEncodersKnowTheDeviceBeforeTheFormats(t *testing.T) {
	both(t, func(t *testing.T, asynchronous bool) {
		device := openDevice(t)
		fake := newDeviceEncoder(t, asynchronous)
		session, err := fake.open(vendorNone, device, fullHD)
		if err != nil {
			t.Fatal(err)
		}
		if _, onDevice := session.(*deviceSession); !onDevice || fake.manager == nil {
			t.Fatal("the encoder does not use the graphics device")
		}
		session.Close()
		assertSteps(t, fake,
			"activate", "manager", "output type", "input type", "input needs", "begin", "start",
			"flush", "end", "no manager", "shut down")
	})
}

func TestEncodersThatRefuseAFormatOnTheDeviceReadFromMemory(t *testing.T) {
	cases := map[string][]string{
		"output type": {"output type", "no manager", "output type", "input type"},
		"input type":  {"output type", "input type", "no manager", "output type", "input type"},
	}
	for refused, negotiation := range cases {
		t.Run(refused, func(t *testing.T) {
			both(t, func(t *testing.T, asynchronous bool) {
				device := openDevice(t)
				fake := newDeviceEncoder(t, asynchronous)
				fake.onlyInMemory = map[string]bool{refused: true}
				session := fake.mustOpen(t, vendorNone, device)
				assertReadsFromMemory(t, fake, session)
				want := slices.Concat([]string{"activate", "manager"}, negotiation,
					[]string{"input needs", "begin", "start", "picture"})
				assertSteps(t, fake, want...)
			})
		})
	}
}

func TestFormatsRefusedEverywhereAreReported(t *testing.T) {
	const refused win32.Result = 0xc00d36b4
	device := openDevice(t)
	fake := newDeviceEncoder(t, true)
	fake.failing = map[string]win32.Result{"input type": refused}
	if _, err := fake.open(vendorNone, device, fullHD); !errors.Is(err, refused) {
		t.Fatalf("got %v", err)
	}
	if fake.manager != nil {
		t.Fatal("the encoder keeps the graphics device")
	}
	assertSteps(t, fake, "activate", "manager", "output type", "input type", "no manager",
		"output type", "input type", "shut down")
}

func TestABrokenStartLeavesNothingBehind(t *testing.T) {
	const refused win32.Result = 0x80070005
	for _, step := range []string{"activate", "output type", "input type", "input needs", "begin", "start"} {
		t.Run(step, func(t *testing.T) {
			fake := newFakeEncoder(t, true)
			fake.failing = map[string]win32.Result{step: refused}
			if _, err := fake.open(vendorNone, nil, fullHD); !errors.Is(err, refused) {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestBaselineIsLeftToOtherEncodersOnNvidia(t *testing.T) {
	fake := newFakeEncoder(t, true)
	settings := fullHD
	settings.Profile = media.ProfileBaseline
	if _, err := fake.open(vendorNvidia, nil, settings); !errors.Is(err, errBaselineRefused) {
		t.Fatalf("got %v", err)
	}
	if len(fake.calls) != 0 {
		t.Fatalf("the encoder saw %v", fake.calls)
	}
}

func assertNumbers(t *testing.T, described foundation.Attributes, want map[string]uint32) {
	t.Helper()
	for key, value := range want {
		identifier := win32.Identifier(key)
		if got, err := described.Number(&identifier); err != nil || got != value {
			t.Errorf("%s is %d (%v), want %d", key, got, err, value)
		}
	}
}

func assertPairs(t *testing.T, described foundation.Attributes, want map[string]uint64) {
	t.Helper()
	for key, value := range want {
		if got := readWide(t, described, win32.Identifier(key)); got != value {
			t.Errorf("%s is %#x, want %#x", key, got, value)
		}
	}
}

func assertIdentifier(t *testing.T, described foundation.Attributes, key, want string) {
	t.Helper()
	if got := readIdentifier(t, described, win32.Identifier(key)); got != win32.Identifier(want) {
		t.Errorf("%s is %s, want %s", key, got, want)
	}
}

func readWide(t *testing.T, described foundation.Attributes, key windows.GUID) uint64 {
	t.Helper()
	const methodGetWideNumber = 8
	var value uint64
	if err := described.Call(methodGetWideNumber, uintptr(unsafe.Pointer(&key)), uintptr(unsafe.Pointer(&value))); err != nil {
		t.Fatal(err)
	}
	return value
}

func readIdentifier(t *testing.T, described foundation.Attributes, key windows.GUID) windows.GUID {
	t.Helper()
	const methodGetIdentifier = 10
	var value windows.GUID
	if err := described.Call(methodGetIdentifier, uintptr(unsafe.Pointer(&key)), uintptr(unsafe.Pointer(&value))); err != nil {
		t.Fatal(err)
	}
	return value
}
