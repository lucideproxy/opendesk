//go:build windows

package foundation

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/lucideproxy/opendesk/host/internal/win32"
)

const (
	methodGetNumber     = 7
	methodGetTextLength = 11
	methodGetText       = 12
	methodGetBlobSize   = 14
	methodGetBlob       = 15
	methodSetNumber     = 21
	methodSetPair       = 22
	methodSetIdentifier = 24
	methodSetBlob       = 26
)

const ErrNoAttribute win32.Result = 0xc00d36e6

type Attributes struct{ *win32.Object }

func NewAttributes() (Attributes, error) {
	const expected = 1
	var created *win32.Object
	if err := call(createAttributes, uintptr(unsafe.Pointer(&created)), expected); err != nil {
		return Attributes{}, fmt.Errorf("create an attribute store: %w", err)
	}
	return Attributes{created}, nil
}

func (a Attributes) SetNumber(key *windows.GUID, value uint32) error {
	return a.Call(methodSetNumber, uintptr(unsafe.Pointer(key)), uintptr(value))
}

func (a Attributes) SetPair(key *windows.GUID, first, second uint32) error {
	return a.Call(methodSetPair, uintptr(unsafe.Pointer(key)), uintptr(uint64(first)<<32|uint64(second)))
}

func (a Attributes) SetIdentifier(key, value *windows.GUID) error {
	return a.Call(methodSetIdentifier, uintptr(unsafe.Pointer(key)), uintptr(unsafe.Pointer(value)))
}

func (a Attributes) SetBlob(key *windows.GUID, value []byte) error {
	return a.Call(methodSetBlob, uintptr(unsafe.Pointer(key)),
		uintptr(unsafe.Pointer(unsafe.SliceData(value))), uintptr(len(value)))
}

func (a Attributes) Number(key *windows.GUID) (uint32, error) {
	var value uint32
	err := a.Call(methodGetNumber, uintptr(unsafe.Pointer(key)), uintptr(unsafe.Pointer(&value)))
	return value, err
}

func (a Attributes) IsSet(key *windows.GUID) bool {
	value, err := a.Number(key)
	return err == nil && value != 0
}

func (a Attributes) Text(key *windows.GUID) (string, error) {
	var length uint32
	err := a.Call(methodGetTextLength, uintptr(unsafe.Pointer(key)), uintptr(unsafe.Pointer(&length)))
	if err != nil {
		return "", err
	}
	text := make([]uint16, length+1)
	err = a.Call(methodGetText, uintptr(unsafe.Pointer(key)),
		uintptr(unsafe.Pointer(unsafe.SliceData(text))), uintptr(len(text)), 0)
	if err != nil {
		return "", err
	}
	return windows.UTF16ToString(text), nil
}

func (a Attributes) Blob(key *windows.GUID) ([]byte, error) {
	var size uint32
	err := a.Call(methodGetBlobSize, uintptr(unsafe.Pointer(key)), uintptr(unsafe.Pointer(&size)))
	if err != nil || size == 0 {
		return nil, err
	}
	value := make([]byte, size)
	err = a.Call(methodGetBlob, uintptr(unsafe.Pointer(key)),
		uintptr(unsafe.Pointer(unsafe.SliceData(value))), uintptr(size), 0)
	if err != nil {
		return nil, err
	}
	return value, nil
}
