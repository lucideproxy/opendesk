//go:build windows

package foundation

import (
	"errors"
	"fmt"
	"unsafe"

	"github.com/lucideproxy/opendesk/host/internal/win32"
)

const (
	methodGetStreamIdentifiers = 5
	methodGetInputNeeds        = 6
	methodGetOutputNeeds       = 7
	methodGetAttributes        = 8
	methodGetOutputOffer       = 14
	methodSetInputType         = 15
	methodSetOutputType        = 16
	methodGetOutputType        = 18
	methodProcessMessage       = 23
	methodProcessInput         = 24
	methodProcessOutput        = 25

	messageFlush          = 0x00000000
	messageSetManager     = 0x00000002
	messageBeginStreaming = 0x10000000
	messageEndStreaming   = 0x10000001
	messageStartOfStream  = 0x10000003

	providesSamples = 0x100 | 0x200
)

const (
	ErrNeedsMoreInput win32.Result = 0xc00d6d72
	ErrNotAccepting   win32.Result = 0xc00d36b5
	ErrFormatChanged  win32.Result = 0xc00d6d61
	errNotImplemented win32.Result = 0x80004001
)

type Transform struct {
	*win32.Object
	input, output uint32
}

type inputNeeds struct {
	longestLatency int64
	flags          uint32
	size           uint32
	lookahead      uint32
	alignment      uint32
}

type outputNeeds struct {
	flags     uint32
	size      uint32
	alignment uint32
}

type outputSlot struct {
	stream uint32
	sample *win32.Object
	status uint32
	events *win32.Object
}

func (t *Transform) FindStreams() error {
	var input, output uint32
	err := t.Call(methodGetStreamIdentifiers,
		1, uintptr(unsafe.Pointer(&input)), 1, uintptr(unsafe.Pointer(&output)))
	if errors.Is(err, errNotImplemented) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("find the streams of the encoder: %w", err)
	}
	t.input, t.output = input, output
	return nil
}

func (t Transform) Attributes() (Attributes, error) {
	var found *win32.Object
	if err := t.Call(methodGetAttributes, uintptr(unsafe.Pointer(&found))); err != nil {
		return Attributes{}, err
	}
	return Attributes{found}, nil
}

func (t Transform) Codec() (Codec, error) {
	found, err := t.As(&interfaceCodec)
	return Codec{found}, err
}

func (t Transform) SetFormat(format VideoFormat) error {
	encoded, err := format.Encoded()
	if err != nil {
		return err
	}
	defer encoded.Release()
	if err := t.Call(methodSetOutputType, uintptr(t.output), uintptr(unsafe.Pointer(encoded.Object)), 0); err != nil {
		return fmt.Errorf("choose the encoded format: %w", err)
	}
	raw, err := format.Raw()
	if err != nil {
		return err
	}
	defer raw.Release()
	if err := t.Call(methodSetInputType, uintptr(t.input), uintptr(unsafe.Pointer(raw.Object)), 0); err != nil {
		return fmt.Errorf("choose the picture format: %w", err)
	}
	return nil
}

func (t Transform) AcceptOfferedFormat() error {
	const first = 0
	var offered *win32.Object
	err := t.Call(methodGetOutputOffer, uintptr(t.output), first, uintptr(unsafe.Pointer(&offered)))
	if err != nil {
		return fmt.Errorf("read the new encoded format: %w", err)
	}
	defer offered.Release()
	if err := t.Call(methodSetOutputType, uintptr(t.output), uintptr(unsafe.Pointer(offered)), 0); err != nil {
		return fmt.Errorf("accept the new encoded format: %w", err)
	}
	return nil
}

func (t Transform) SequenceHeader() ([]byte, error) {
	var current *win32.Object
	if err := t.Call(methodGetOutputType, uintptr(t.output), uintptr(unsafe.Pointer(&current))); err != nil {
		return nil, fmt.Errorf("read the encoded format: %w", err)
	}
	defer current.Release()
	return MediaType{Attributes{current}}.SequenceHeader()
}

func (t Transform) UseDevice(manager DeviceManager) error {
	return t.notify(messageSetManager, uintptr(unsafe.Pointer(manager.Object)))
}

func (t Transform) ForgetDevice() error { return t.notify(messageSetManager, 0) }

func (t Transform) BeginStreaming() error {
	return errors.Join(t.notify(messageFlush, 0), t.notify(messageBeginStreaming, 0), t.notify(messageStartOfStream, 0))
}

func (t Transform) EndStreaming() error {
	return errors.Join(t.notify(messageFlush, 0), t.notify(messageEndStreaming, 0))
}

//go:uintptrescapes
func (t Transform) notify(message uint32, parameter uintptr) error {
	return t.Call(methodProcessMessage, uintptr(message), parameter)
}

func (t Transform) InputLayout(needed int) (size, alignment int, err error) {
	var needs inputNeeds
	if err := t.Call(methodGetInputNeeds, uintptr(t.input), uintptr(unsafe.Pointer(&needs))); err != nil {
		return 0, 0, fmt.Errorf("read what the encoder needs: %w", err)
	}
	return max(needed, int(needs.size)), int(needs.alignment), nil
}

func (t Transform) Put(sample Sample) error {
	return t.Call(methodProcessInput, uintptr(t.input), uintptr(unsafe.Pointer(sample.Object)), 0)
}

func (t Transform) Take() (Sample, error) {
	slot := outputSlot{stream: t.output}
	prepared, err := t.prepareOutput()
	if err != nil {
		return Sample{}, err
	}
	slot.sample = prepared.Object
	var status uint32
	err = t.Call(methodProcessOutput, 0, 1, uintptr(unsafe.Pointer(&slot)), uintptr(unsafe.Pointer(&status)))
	slot.events.Release()
	if err != nil {
		prepared.Release()
		return Sample{}, err
	}
	return Sample{Attributes{slot.sample}}, nil
}

func (t Transform) prepareOutput() (Sample, error) {
	var needs outputNeeds
	if err := t.Call(methodGetOutputNeeds, uintptr(t.output), uintptr(unsafe.Pointer(&needs))); err != nil {
		return Sample{}, fmt.Errorf("read what the encoder returns: %w", err)
	}
	if needs.flags&providesSamples != 0 {
		return Sample{}, nil
	}
	buffer, err := NewBuffer(int(needs.size), int(needs.alignment))
	if err != nil {
		return Sample{}, err
	}
	defer buffer.Release()
	return NewSample(buffer)
}
