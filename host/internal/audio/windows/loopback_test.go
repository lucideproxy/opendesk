//go:build windows

package windows

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/lucideproxy/opendesk/host/internal/audio"
	"github.com/lucideproxy/opendesk/host/internal/media/windows/comtest"
	"github.com/lucideproxy/opendesk/host/internal/win32"
)

const (
	noDevice    win32.Result = 0x80070490
	deviceGone  win32.Result = 0x88890004
	outOfOrder  win32.Result = 0x88890007
	bufferEmpty              = 0x08890001
)

var allocate = windows.NewLazySystemDLL("ole32.dll").NewProc("CoTaskMemAlloc")

type packet struct {
	samples []float32
	silent  bool
	failure win32.Result
}

type fakePart struct {
	comtest.Object
	speakers *fakeSpeakers
}

type fakeSpeakers struct {
	enumerator fakePart
	device     fakePart
	client     fakePart
	capture    fakePart

	name    string
	next    string
	missing bool
	flow    uintptr
	flags   uintptr
	format  waveFormat
	packets []packet
	lent    []float32
	started int
	stopped int
	refused int
}

var (
	enumeratorMethods = comtest.NewTable(map[int]any{4: findOutput})
	deviceMethods     = comtest.NewTable(map[int]any{3: activate, 5: identify})
	clientMethods     = comtest.NewTable(map[int]any{3: initialize, 10: start, 11: stop, 14: service})
	captureMethods    = comtest.NewTable(map[int]any{3: takeBuffer, 4: returnBuffer, 5: nextPacket})
)

func newFakeSpeakers(name string, packets ...packet) (*fakeSpeakers, *devices) {
	made := &fakeSpeakers{name: name, packets: packets}
	made.enumerator.speakers, made.device.speakers = made, made
	made.client.speakers, made.capture.speakers = made, made
	made.device.Become(deviceMethods)
	made.client.Become(clientMethods)
	made.capture.Become(captureMethods)
	return made, &devices{enumerator: made.enumerator.Become(enumeratorMethods)}
}

func lend(part *fakePart, to **win32.Object) uintptr {
	part.Pointer().Value(1)
	*to = part.Pointer()
	return comtest.Succeeded
}

func findOutput(f *fakePart, flow, _ uintptr, found **win32.Object) uintptr {
	if f.speakers.missing {
		return uintptr(noDevice)
	}
	f.speakers.flow = flow
	return lend(&f.speakers.device, found)
}

func identify(f *fakePart, name **uint16) uintptr {
	text, err := windows.UTF16FromString(f.speakers.name)
	if err != nil {
		return comtest.NotImplemented
	}
	memory, _, _ := allocate.Call(uintptr(len(text) * 2))
	*name = *(**uint16)(unsafe.Pointer(&memory))
	copy(unsafe.Slice(*name, len(text)), text)
	return comtest.Succeeded
}

func activate(f *fakePart, _ *windows.GUID, _, _ uintptr, client **win32.Object) uintptr {
	return lend(&f.speakers.client, client)
}

func initialize(f *fakePart, _, flags, _, _ uintptr, format *waveFormat, _ uintptr) uintptr {
	f.speakers.flags, f.speakers.format = flags, *format
	return comtest.Succeeded
}

func start(f *fakePart) uintptr {
	f.speakers.started++
	return comtest.Succeeded
}

func stop(f *fakePart) uintptr {
	f.speakers.stopped++
	return comtest.Succeeded
}

func service(f *fakePart, _ *windows.GUID, capture **win32.Object) uintptr {
	return lend(&f.speakers.capture, capture)
}

func nextPacket(f *fakePart, moments *uint32) uintptr {
	*moments = 0
	if len(f.speakers.packets) > 0 {
		*moments = uint32(max(1, len(f.speakers.packets[0].samples)/audio.Channels))
	} else if f.speakers.next != "" {
		f.speakers.name, f.speakers.next = f.speakers.next, ""
	}
	return comtest.Succeeded
}

func takeBuffer(f *fakePart, data **float32, moments, flags *uint32, _, _ uintptr) uintptr {
	speakers := f.speakers
	if speakers.lent != nil {
		speakers.refused++
		return uintptr(outOfOrder)
	}
	next := speakers.packets[0]
	speakers.packets = speakers.packets[1:]
	if next.failure != 0 {
		return uintptr(next.failure)
	}
	if len(next.samples) == 0 {
		*moments = 0
		return bufferEmpty
	}
	speakers.lent = next.samples
	*data, *moments, *flags = &next.samples[0], uint32(len(next.samples)/audio.Channels), 0
	if next.silent {
		*flags = bufferIsSilent
	}
	return comtest.Succeeded
}

func returnBuffer(f *fakePart, moments uintptr) uintptr {
	if int(moments)*audio.Channels != len(f.speakers.lent) {
		f.speakers.refused++
		return uintptr(outOfOrder)
	}
	f.speakers.lent = nil
	return comtest.Succeeded
}

func (f *fakeSpeakers) assertReleased(t *testing.T) {
	t.Helper()
	for name, part := range map[string]*fakePart{
		"device": &f.device, "client": &f.client, "capture client": &f.capture,
	} {
		if left := part.References() - 1; left != 0 {
			t.Errorf("%d references to the %s are left", left, name)
		}
	}
	if f.started != f.stopped || f.lent != nil || f.refused != 0 {
		t.Errorf("started %d times, stopped %d times, %d calls came at the wrong time", f.started, f.stopped, f.refused)
	}
}

func listen(t *testing.T, devices *devices, until func(heard []float32) bool) ([]float32, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	var heard []float32
	err := followOutput(ctx, devices, func(block audio.Block) {
		heard = append(heard, block.Samples...)
		if until(heard) {
			cancel()
		}
	})
	return heard, err
}

func TestOnlyWhatTheSpeakersPlayIsHeard(t *testing.T) {
	speakers, devices := newFakeSpeakers("speakers",
		packet{samples: []float32{0.1, -0.1, 0.2, -0.2}}, packet{},
		packet{samples: []float32{9, 9}, silent: true}, packet{samples: []float32{0.3, -0.3}})
	want := []float32{0.1, -0.1, 0.2, -0.2, 0, 0, 0.3, -0.3}
	heard, err := listen(t, devices, func(heard []float32) bool { return len(heard) >= len(want) })
	if err != nil || !slices.Equal(heard, want) {
		t.Fatalf("heard %v, %v", heard, err)
	}
	if speakers.flow != playbackDevices || speakers.flags&listenToPlayback == 0 {
		t.Errorf("flow %d with flags %#x can record a microphone", speakers.flow, speakers.flags)
	}
	format := waveFormat{
		Kind: floatSamples, Channels: 2, SampleRate: 48_000, BytesPerSecond: 384_000, BlockAlign: 8, BitsPerSample: 32,
	}
	if speakers.format != format {
		t.Errorf("asked for %+v", speakers.format)
	}
	speakers.assertReleased(t)
}

func TestListeningFollowsTheDefaultDevice(t *testing.T) {
	speakers, devices := newFakeSpeakers("speakers")
	speakers.next = "headphones"
	_, err := listen(t, devices, func([]float32) bool { return false })
	if err != nil || speakers.started != 2 {
		t.Fatalf("started %d times, %v", speakers.started, err)
	}
	speakers.assertReleased(t)
}

func TestAMissingOrUnpluggedDeviceIsReported(t *testing.T) {
	speakers, devices := newFakeSpeakers("speakers", packet{failure: deviceGone})
	if _, err := listen(t, devices, func([]float32) bool { return false }); !errors.Is(err, deviceGone) {
		t.Errorf("got %v", err)
	}
	speakers.missing = true
	if _, err := listen(t, devices, func([]float32) bool { return false }); !errors.Is(err, noDevice) {
		t.Errorf("got %v", err)
	}
	speakers.assertReleased(t)
}
