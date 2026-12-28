//go:build windows

package foundation

import (
	"errors"
	"fmt"
	"unsafe"

	"github.com/lucideproxy/opendesk/host/internal/win32"
)

const (
	methodGetEvent       = 3
	methodGetEventType   = 33
	methodGetEventStatus = 35
)

const (
	EventFailed     = 1
	EventNeedInput  = 601
	EventHaveOutput = 602
	withoutWaiting  = 1

	errNoEvent win32.Result = 0xc00d3e80
)

var errEncoderFailed = errors.New("the encoder reported a failure")

type Events struct{ *win32.Object }

func (t Transform) Unlock() (Events, error) {
	attributes, err := t.Attributes()
	if errors.Is(err, errNotImplemented) {
		return Events{}, nil
	}
	if err != nil {
		return Events{}, fmt.Errorf("read the attributes of the encoder: %w", err)
	}
	defer attributes.Release()
	if !attributes.IsSet(&keyAsynchronous) {
		return Events{}, nil
	}
	if err := attributes.SetNumber(&keyUnlock, 1); err != nil {
		return Events{}, fmt.Errorf("unlock the encoder: %w", err)
	}
	found, err := t.As(&interfaceEventGenerator)
	return Events{found}, err
}

func (t Transform) WorksOnDevice() bool {
	attributes, err := t.Attributes()
	if err != nil {
		return false
	}
	defer attributes.Release()
	return attributes.IsSet(&keyD3D11Aware)
}

func (e Events) Next() (kind uint32, waiting bool, err error) {
	var event *win32.Object
	err = e.Call(methodGetEvent, withoutWaiting, uintptr(unsafe.Pointer(&event)))
	if errors.Is(err, errNoEvent) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("read the events of the encoder: %w", err)
	}
	defer event.Release()
	var status uint32
	err = errors.Join(
		event.Call(methodGetEventType, uintptr(unsafe.Pointer(&kind))),
		event.Call(methodGetEventStatus, uintptr(unsafe.Pointer(&status))),
	)
	if err != nil {
		return 0, false, fmt.Errorf("read an event of the encoder: %w", err)
	}
	if err := win32.Check(uintptr(status)); err != nil || kind == EventFailed {
		return kind, true, errors.Join(errEncoderFailed, err)
	}
	return kind, true, nil
}
