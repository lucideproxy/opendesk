//go:build windows

package windows

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/lucideproxy/opendesk/host/internal/media/mediatest"
	"github.com/lucideproxy/opendesk/host/internal/media/windows/comtest"
	"github.com/lucideproxy/opendesk/host/internal/media/windows/foundation"
	"github.com/lucideproxy/opendesk/host/internal/win32"
)

const (
	unexpectedCall     win32.Result = 0x8000ffff
	lockedEncoder      win32.Result = 0xc00d6d77
	unspecifiedFailure win32.Result = 0x80004005
	noEventWaiting     win32.Result = 0xc00d3e80
	formatNotChosen    win32.Result = 0xc00d6d60
	unsupportedDevice  win32.Result = 0xc00d6d76

	flushMessage     = 0x0
	managerMessage   = 0x2
	beginMessage     = 0x10000000
	endMessage       = 0x10000001
	startMessage     = 0x10000003
	returnsSamples   = 0x100
	encodedRoom      = 4096
	inputCredits     = 2
	encodingDuration = 2 * time.Millisecond
)

var (
	transformIdentity = win32.Identifier("bf94c121-5b05-4e6f-8000-ba598961414d")
	codecIdentity     = win32.Identifier("901db4c7-31ce-41a2-85dc-8fa0bf41b8da")
	generatorIdentity = win32.Identifier("2cd0bd52-bcd5-4b89-b62c-eadc0c031e7d")
	asynchronousKey   = win32.Identifier("f81a699a-649a-497d-8c73-29f8fed6ad7a")
	unlockKey         = win32.Identifier("e5666d6b-3422-4eb6-a421-da7db1f8e207")
	deviceAwareKey    = win32.Identifier("206b4fc8-fcf9-4c51-afe3-9764369e33a0")
	sequenceHeaderKey = win32.Identifier("3c036de7-3ad0-4c9e-9216-ee6d6ac21cb3")
	textureIdentity   = win32.Identifier("6f15aaf2-d208-4e89-9ab4-489535d34f9c")
	graphicsBuffer    = win32.Identifier("e7174cfa-1c9e-48b1-8866-626226bfc258")

	createEvent = windows.NewLazySystemDLL("mfplat.dll").NewProc("MFCreateMediaEvent")
)

type fakeActivation struct {
	comtest.Object
	encoder *fakeEncoder
}

type fakeCodec struct {
	comtest.Object
	encoder *fakeEncoder
}

type fakeGenerator struct {
	comtest.Object
	encoder *fakeEncoder
}

type codecValue struct {
	setting windows.GUID
	kind    uint16
	value   uint64
}

type plannedEvent struct {
	kind   uint32
	status win32.Result
	due    time.Time
}

type fakeInput struct {
	at      time.Duration
	bytes   int
	texture *win32.Object
}

type fakeEncoder struct {
	comtest.Object
	activation fakeActivation
	codec      fakeCodec
	generator  fakeGenerator
	attributes foundation.Attributes

	asynchronous  bool
	ownSamples    bool
	bareKeyframes bool
	refusals      int
	formatChanges int
	stuck         bool
	keepsSamples  bool
	failing       map[string]win32.Result
	onlyInMemory  map[string]bool
	refusedValues map[codecValue]bool

	calls       []string
	settings    []codecValue
	encodedType foundation.Attributes
	rawType     foundation.Attributes
	manager     *win32.Object
	onPicture   func()
	events      []plannedEvent
	credits     int
	available   int
	outputs     []foundation.Sample
	inputs      []fakeInput
	kept        []foundation.Sample
	keyframe    bool
	faults      []string
}

var (
	activationMethods = comtest.NewTable(map[int]any{
		33: (*fakeActivation).activate,
		34: (*fakeActivation).shutDown,
	})
	codecMethods = comtest.NewTable(map[int]any{
		4: (*fakeCodec).canChange,
		9: (*fakeCodec).set,
	})
	generatorMethods = comtest.NewTable(map[int]any{3: (*fakeGenerator).next})
	encoderMethods   = comtest.NewTable(map[int]any{
		5:  (*fakeEncoder).identifyStreams,
		6:  (*fakeEncoder).describeInput,
		7:  (*fakeEncoder).describeOutput,
		8:  (*fakeEncoder).getAttributes,
		14: (*fakeEncoder).offerOutputType,
		15: (*fakeEncoder).setInputType,
		16: (*fakeEncoder).setOutputType,
		18: (*fakeEncoder).currentOutputType,
		23: (*fakeEncoder).receive,
		24: (*fakeEncoder).take,
		25: (*fakeEncoder).give,
	})
)

func newFakeEncoder(t *testing.T, asynchronous bool) *fakeEncoder {
	t.Helper()
	leave, err := mediaFoundation{}.EnterThread()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(leave)
	made := &fakeEncoder{asynchronous: asynchronous, keyframe: true}
	made.activation.encoder, made.codec.encoder, made.generator.encoder = made, made, made
	made.activation.Become(activationMethods)
	made.Offer(codecIdentity, made.codec.Become(codecMethods))
	made.Offer(generatorIdentity, made.generator.Become(generatorMethods))
	made.Become(encoderMethods)
	made.attributes, err = foundation.NewAttributes()
	if err != nil {
		t.Fatal(err)
	}
	if asynchronous {
		err = made.attributes.SetNumber(&asynchronousKey, 1)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { made.assertUnused(t) })
	return made
}

func (f *fakeEncoder) assertUnused(t *testing.T) {
	t.Helper()
	f.forgetTypes()
	f.returnSamples(len(f.kept))
	f.attributes.Release()
	for _, output := range f.outputs {
		output.Release()
	}
	left := []int{f.References(), f.activation.References(), f.codec.References(), f.generator.References()}
	if want := []int{1, 1, 1, 1}; !slices.Equal(left, want) {
		t.Errorf("references to the encoder, its activation, settings and events: %v, want %v", left, want)
	}
	for _, fault := range f.faults {
		t.Error(fault)
	}
}

func (f *fakeEncoder) forgetTypes() {
	f.encodedType.Release()
	f.rawType.Release()
	f.manager.Release()
	f.encodedType, f.rawType, f.manager = foundation.Attributes{}, foundation.Attributes{}, nil
}

func (f *fakeEncoder) returnSamples(count int) {
	for _, sample := range f.kept[:count] {
		sample.Release()
	}
	f.kept = f.kept[count:]
}

func (f *fakeEncoder) steps() []string {
	return slices.DeleteFunc(slices.Clone(f.calls), func(step string) bool { return step == "set" })
}

func (f *fakeEncoder) called(name string) uintptr {
	f.calls = append(f.calls, name)
	if f.onlyInMemory[name] && f.manager != nil {
		return uintptr(unsupportedDevice)
	}
	return uintptr(f.failing[name])
}

func (f *fakeEncoder) unlocked() bool {
	return !f.asynchronous || f.attributes.IsSet(&unlockKey)
}

func (f *fakeEncoder) fault(format string, details ...any) uintptr {
	f.faults = append(f.faults, fmt.Sprintf(format, details...))
	return uintptr(unexpectedCall)
}

func (f *fakeEncoder) schedule(kind uint32, after time.Duration) {
	if f.asynchronous {
		f.events = append(f.events, plannedEvent{kind: kind, due: time.Now().Add(after)})
	}
}

func (a *fakeActivation) activate(identity *windows.GUID, created **win32.Object) uintptr {
	if *identity != transformIdentity {
		return a.encoder.fault("asked for %s instead of a transform", identity)
	}
	if failure := a.encoder.called("activate"); failure != 0 {
		return failure
	}
	*created = a.encoder.Pointer()
	(*created).Value(1)
	return comtest.Succeeded
}

func (a *fakeActivation) shutDown() uintptr { return a.encoder.called("shut down") }

func (c *fakeCodec) canChange(setting *windows.GUID) uintptr {
	const no = 1
	if *setting == foundation.SettingLowLatency || *setting == foundation.SettingArithmeticCode {
		return no
	}
	return comtest.Succeeded
}

func (c *fakeCodec) set(setting *windows.GUID, value *codecVariant) uintptr {
	given := codecValue{setting: *setting, kind: value.kind, value: value.value}
	if c.encoder.refusedValues[given] {
		return comtest.NotImplemented
	}
	c.encoder.settings = append(c.encoder.settings, given)
	if *setting == foundation.SettingForceKeyframe {
		c.encoder.keyframe = true
	}
	return c.encoder.called("set")
}

type codecVariant struct {
	kind     uint16
	reserved [3]uint16
	value    uint64
	second   uint64
}

func (g *fakeGenerator) next(flags uint32, event **win32.Object) uintptr {
	const withoutWaiting = 1
	encoder := g.encoder
	if flags != withoutWaiting {
		return encoder.fault("waited for an event with flags %d", flags)
	}
	for index, planned := range encoder.events {
		if time.Now().Before(planned.due) {
			continue
		}
		encoder.events = slices.Delete(encoder.events, index, index+1)
		switch planned.kind {
		case foundation.EventNeedInput:
			encoder.credits++
		case foundation.EventHaveOutput:
			encoder.available++
		}
		noDetails, noValue := windows.GUID{}, codecVariant{}
		result, _, _ := createEvent.Call(uintptr(planned.kind), uintptr(unsafe.Pointer(&noDetails)),
			uintptr(planned.status), uintptr(unsafe.Pointer(&noValue)), uintptr(unsafe.Pointer(event)))
		return result
	}
	return uintptr(noEventWaiting)
}

func (f *fakeEncoder) getAttributes(found **win32.Object) uintptr {
	f.attributes.Value(1)
	*found = f.attributes.Object
	return comtest.Succeeded
}

func (f *fakeEncoder) setOutputType(_ uint32, chosen *win32.Object, _ uint32) uintptr {
	if failure := f.called("output type"); failure != 0 {
		return failure
	}
	chosen.Value(1)
	f.encodedType.Release()
	f.encodedType = foundation.Attributes{Object: chosen}
	return comtest.Succeeded
}

func (f *fakeEncoder) setInputType(_ uint32, chosen *win32.Object, _ uint32) uintptr {
	if failure := f.called("input type"); failure != 0 {
		return failure
	}
	if !f.unlocked() {
		return uintptr(lockedEncoder)
	}
	if f.encodedType.Object == nil {
		return uintptr(formatNotChosen)
	}
	chosen.Value(1)
	f.rawType.Release()
	f.rawType = foundation.Attributes{Object: chosen}
	return comtest.Succeeded
}

func (f *fakeEncoder) currentOutputType(_ uint32, current **win32.Object) uintptr {
	if err := f.encodedType.SetBlob(&sequenceHeaderKey, mediatest.FullHDHeader()); err != nil {
		return f.fault("store the sequence header: %v", err)
	}
	f.encodedType.Value(1)
	*current = f.encodedType.Object
	return comtest.Succeeded
}

func (f *fakeEncoder) offerOutputType(_, index uint32, offered **win32.Object) uintptr {
	if index != 0 {
		return f.fault("asked for offer %d", index)
	}
	f.encodedType.Value(1)
	*offered = f.encodedType.Object
	return f.called("offer")
}

func (f *fakeEncoder) identifyStreams(uint32, *uint32, uint32, *uint32) uintptr {
	if !f.unlocked() {
		return uintptr(lockedEncoder)
	}
	return comtest.NotImplemented
}

func (f *fakeEncoder) describeInput(_ uint32, needs *[3]uint64) uintptr {
	if !f.unlocked() {
		return uintptr(lockedEncoder)
	}
	*needs = [3]uint64{}
	return f.called("input needs")
}

func (f *fakeEncoder) describeOutput(_ uint32, needs *[3]uint32) uintptr {
	*needs = [3]uint32{0, encodedRoom, 0}
	if f.ownSamples {
		needs[0] = returnsSamples
	}
	return comtest.Succeeded
}

func (f *fakeEncoder) receive(message uint32, parameter *win32.Object) uintptr {
	names := map[uint32]string{
		flushMessage: "flush", managerMessage: "manager", beginMessage: "begin", endMessage: "end", startMessage: "start",
	}
	name, known := names[message]
	if !known {
		return f.fault("unknown message %#x", message)
	}
	if !f.unlocked() {
		return uintptr(lockedEncoder)
	}
	switch message {
	case managerMessage:
		if parameter == nil {
			name = "no manager"
		} else {
			if f.encodedType.Object != nil || f.rawType.Object != nil {
				return f.fault("got the graphics device after the formats")
			}
			parameter.Value(1)
		}
		f.manager.Release()
		f.manager = parameter
	case flushMessage:
		if !slices.Contains(f.calls, "begin") {
			return uintptr(unspecifiedFailure)
		}
	case startMessage:
		for range inputCredits {
			f.schedule(foundation.EventNeedInput, 0)
		}
	}
	return f.called(name)
}

func (f *fakeEncoder) take(_ uint32, picture *win32.Object, _ uint32) uintptr {
	if f.asynchronous {
		if f.credits == 0 {
			return f.fault("got a picture without asking for one")
		}
		f.credits--
	}
	if f.refusals > 0 {
		f.refusals--
		f.schedule(foundation.EventNeedInput, encodingDuration)
		return uintptr(foundation.ErrNotAccepting)
	}
	f.called("picture")
	if f.onPicture != nil {
		f.onPicture()
	}
	sample := foundation.Sample{Attributes: foundation.Attributes{Object: picture}}
	at, err := sample.Time()
	if err != nil {
		return f.fault("a picture has no time: %v", err)
	}
	input := fakeInput{at: at}
	const methodGetBuffer = 40
	var content *win32.Object
	if err := picture.Call(methodGetBuffer, 0, uintptr(unsafe.Pointer(&content))); err != nil {
		return f.fault("a picture has no content: %v", err)
	}
	defer content.Release()
	if err := input.read(content); err != nil {
		return f.fault("a picture is unreadable: %v", err)
	}
	f.inputs = append(f.inputs, input)
	if f.keepsSamples {
		picture.Value(keep)
		f.kept = append(f.kept, sample)
	}
	if err := f.encode(at); err != nil {
		return f.fault("encode: %v", err)
	}
	f.schedule(foundation.EventNeedInput, encodingDuration)
	if !f.stuck {
		f.schedule(foundation.EventHaveOutput, encodingDuration)
	}
	return comtest.Succeeded
}

func (i *fakeInput) read(content *win32.Object) error {
	wrapped, err := content.As(&graphicsBuffer)
	if err != nil {
		copied, err := foundation.Buffer{Object: content}.Copy()
		i.bytes = len(copied)
		return err
	}
	defer wrapped.Release()
	const methodGetResource, methodGetCurrentLength = 3, 5
	var length uint32
	err = errors.Join(
		wrapped.Call(methodGetResource, uintptr(unsafe.Pointer(&textureIdentity)), uintptr(unsafe.Pointer(&i.texture))),
		content.Call(methodGetCurrentLength, uintptr(unsafe.Pointer(&length))),
	)
	i.texture.Release()
	i.bytes = int(length)
	return err
}

func (f *fakeEncoder) encode(at time.Duration) error {
	data := mediatest.DeltaPicture()
	if f.keyframe {
		data = mediatest.FullHDKeyframe()
		if f.bareKeyframes {
			data = mediatest.BareKeyframe()
		}
	}
	f.keyframe = false
	content, err := foundation.NewBuffer(encodedRoom, 1)
	if err != nil {
		return err
	}
	defer content.Release()
	if err := content.Write(data); err != nil {
		return err
	}
	encoded, err := foundation.NewSample(content)
	if err != nil {
		return err
	}
	f.outputs = append(f.outputs, encoded)
	return encoded.Schedule(at, 0)
}

type fakeSlot struct {
	_      uint32
	sample *win32.Object
	_      uint32
	_      *win32.Object
}

func (f *fakeEncoder) give(_, count uint32, slot *fakeSlot, _ *uint32) uintptr {
	if count != 1 {
		return f.fault("asked for %d outputs", count)
	}
	if f.asynchronous {
		if f.available == 0 {
			return f.fault("asked for a picture that is not ready")
		}
		f.available--
	}
	if f.formatChanges > 0 {
		f.formatChanges--
		f.schedule(foundation.EventHaveOutput, 0)
		return uintptr(foundation.ErrFormatChanged)
	}
	if len(f.outputs) == 0 || f.stuck {
		return uintptr(foundation.ErrNeedsMoreInput)
	}
	encoded := f.outputs[0]
	f.outputs = f.outputs[1:]
	if f.ownSamples {
		if slot.sample != nil {
			return f.fault("got a sample although the encoder brings its own")
		}
		slot.sample = encoded.Object
		return comtest.Succeeded
	}
	defer encoded.Release()
	return f.copyInto(slot.sample, encoded)
}

func (f *fakeEncoder) copyInto(target *win32.Object, encoded foundation.Sample) uintptr {
	if target == nil {
		return f.fault("got no sample to fill")
	}
	const methodGetBuffer = 40
	var content *win32.Object
	data, err := encoded.Bytes()
	at, timeErr := encoded.Time()
	err = errors.Join(err, timeErr, target.Call(methodGetBuffer, 0, uintptr(unsafe.Pointer(&content))))
	if err != nil {
		return f.fault("fill a sample: %v", err)
	}
	defer content.Release()
	filled := foundation.Sample{Attributes: foundation.Attributes{Object: target}}
	if err := errors.Join(foundation.Buffer{Object: content}.Write(data), filled.Schedule(at, 0)); err != nil {
		return f.fault("fill a sample: %v", err)
	}
	return comtest.Succeeded
}
