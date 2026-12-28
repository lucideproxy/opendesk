//go:build windows

package foundation

import (
	"fmt"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/lucideproxy/opendesk/host/internal/win32"
)

const (
	methodActivate = 33
	methodShutdown = 34

	synchronous   = 0x01
	asynchronous  = 0x02
	hardware      = 0x04
	bestMatchOnly = 0x40
)

type Activation struct{ Attributes }

type registeredType struct{ major, subtype windows.GUID }

type encoderSearch struct {
	input, output registeredType
	found         **win32.Object
	count         uint32
}

type Adapter struct {
	Identifier windows.LUID
	Vendor     uint32
}

func SoftwareEncoders() ([]Activation, error) {
	return listEncoders(synchronous|asynchronous|bestMatchOnly, Attributes{})
}

func HardwareEncoders(on Adapter) ([]Activation, error) {
	if enumerateOnAdapter.Find() != nil {
		return hardwareEncodersByVendor(on.Vendor)
	}
	wanted, err := NewAttributes()
	if err != nil {
		return nil, err
	}
	defer wanted.Release()
	identifier := unsafe.Slice((*byte)(unsafe.Pointer(&on.Identifier)), unsafe.Sizeof(on.Identifier))
	if err := wanted.SetBlob(&keyAdapter, identifier); err != nil {
		return nil, fmt.Errorf("choose the graphics adapter: %w", err)
	}
	return listEncoders(hardware|bestMatchOnly, wanted)
}

func hardwareEncodersByVendor(vendor uint32) ([]Activation, error) {
	all, err := listEncoders(hardware|bestMatchOnly, Attributes{})
	if err != nil {
		return nil, err
	}
	var matching []Activation
	for _, encoder := range all {
		name, err := encoder.Text(&keyVendor)
		if err == nil && strings.EqualFold(name, fmt.Sprintf("VEN_%04X", vendor)) {
			matching = append(matching, encoder)
		} else {
			encoder.Release()
		}
	}
	return matching, nil
}

func listEncoders(flags uint32, wanted Attributes) ([]Activation, error) {
	var pinner runtime.Pinner
	defer pinner.Unpin()
	search := &encoderSearch{
		input:  registeredType{majorTypeVideo, formatNV12},
		output: registeredType{majorTypeVideo, formatH264},
	}
	pinner.Pin(search)
	arguments := append(win32.ByValue(&pinner, categoryVideoEncoder),
		uintptr(flags), uintptr(unsafe.Pointer(&search.input)), uintptr(unsafe.Pointer(&search.output)))
	procedure := enumerate
	if wanted.Object != nil {
		procedure = enumerateOnAdapter
		arguments = append(arguments, uintptr(unsafe.Pointer(wanted.Object)))
	}
	arguments = append(arguments, uintptr(unsafe.Pointer(&search.found)), uintptr(unsafe.Pointer(&search.count)))
	if err := call(procedure, arguments...); err != nil {
		return nil, fmt.Errorf("list the video encoders: %w", err)
	}
	defer windows.CoTaskMemFree(unsafe.Pointer(search.found))
	var found []Activation
	for _, encoder := range unsafe.Slice(search.found, search.count) {
		found = append(found, Activation{Attributes{encoder}})
	}
	return found, nil
}

func (a Activation) Name() string {
	name, err := a.Text(&keyFriendlyName)
	if err != nil {
		return "unnamed encoder"
	}
	return name
}

func (a Activation) Activate() (Transform, error) {
	var created *win32.Object
	err := a.Call(methodActivate, uintptr(unsafe.Pointer(&interfaceTransform)), uintptr(unsafe.Pointer(&created)))
	if err != nil {
		return Transform{}, fmt.Errorf("start %s: %w", a.Name(), err)
	}
	transform, err := newTransform(created)
	if err != nil {
		created.Release()
		return Transform{}, err
	}
	return transform, nil
}

func (a Activation) Shutdown() error { return a.Call(methodShutdown) }
