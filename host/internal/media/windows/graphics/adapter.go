//go:build windows

package graphics

import (
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/lucideproxy/opendesk/host/internal/win32"
)

const (
	methodEnumAdapters     = 12
	methodEnumOutputs      = 7
	methodDescribeAdapter  = 10
	methodDescribeOutput   = 7
	adapterNameLength      = 128
	outputNameLength       = 32
	mostAdaptersAndOutputs = 64
)

type Adapter struct {
	*win32.Object
	Name       string
	Vendor     uint32
	Identifier windows.LUID
}

type adapterDescription struct {
	name            [adapterNameLength]uint16
	vendor          uint32
	device          uint32
	subsystem       uint32
	revision        uint32
	dedicatedVideo  uintptr
	dedicatedSystem uintptr
	sharedSystem    uintptr
	identifier      windows.LUID
	flags           uint32
}

type outputDescription struct {
	name     [outputNameLength]uint16
	area     windows.Rect
	attached int32
	rotation uint32
	monitor  uintptr
}

func AdapterShowing(display string) (*Adapter, error) {
	var factory *win32.Object
	result, _, _ := createFactory.Call(uintptr(unsafe.Pointer(&interfaceFactory)), uintptr(unsafe.Pointer(&factory)))
	if err := win32.Check(result); err != nil {
		return nil, fmt.Errorf("list the graphics adapters: %w", err)
	}
	defer factory.Release()
	for index := range mostAdaptersAndOutputs {
		var found *win32.Object
		err := factory.Call(methodEnumAdapters, uintptr(index), uintptr(unsafe.Pointer(&found)))
		if err != nil {
			return nil, fmt.Errorf("find the graphics adapter of %s: %w", display, err)
		}
		output, err := outputNamed(found, display)
		if err != nil {
			found.Release()
			continue
		}
		output.Release()
		return describeAdapter(found)
	}
	return nil, fmt.Errorf("find the graphics adapter of %s: %w", display, ErrNotFound)
}

func describeAdapter(object *win32.Object) (*Adapter, error) {
	var description adapterDescription
	if err := object.Call(methodDescribeAdapter, uintptr(unsafe.Pointer(&description))); err != nil {
		object.Release()
		return nil, fmt.Errorf("describe the graphics adapter: %w", err)
	}
	return &Adapter{
		Object:     object,
		Name:       windows.UTF16ToString(description.name[:]),
		Vendor:     description.vendor,
		Identifier: description.identifier,
	}, nil
}

func outputNamed(adapter *win32.Object, display string) (*win32.Object, error) {
	for index := range mostAdaptersAndOutputs {
		var output *win32.Object
		if err := adapter.Call(methodEnumOutputs, uintptr(index), uintptr(unsafe.Pointer(&output))); err != nil {
			return nil, err
		}
		var description outputDescription
		err := output.Call(methodDescribeOutput, uintptr(unsafe.Pointer(&description)))
		if err == nil && windows.UTF16ToString(description.name[:]) == display {
			return output, nil
		}
		output.Release()
	}
	return nil, errors.New("too many displays")
}
