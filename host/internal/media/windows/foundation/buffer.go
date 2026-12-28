//go:build windows

package foundation

import (
	"fmt"
	"unsafe"

	"github.com/lucideproxy/opendesk/host/internal/win32"
)

const (
	methodLock             = 3
	methodUnlock           = 4
	methodSetCurrentLength = 6
	methodGetMaxLength     = 7
)

type Buffer struct{ *win32.Object }

func NewBuffer(size, alignment int) (Buffer, error) {
	var created *win32.Object
	err := call(createMemoryBuffer, uintptr(size), uintptr(max(alignment, 1)-1), uintptr(unsafe.Pointer(&created)))
	if err != nil {
		return Buffer{}, fmt.Errorf("allocate %d bytes for a sample: %w", size, err)
	}
	return Buffer{created}, nil
}

func NewTextureBuffer(texture *win32.Object) (Buffer, error) {
	const wholeTexture, topDown = 0, 0
	var created *win32.Object
	err := call(createSurfaceBuffer, uintptr(unsafe.Pointer(&interfaceTexture)), uintptr(unsafe.Pointer(texture)),
		wholeTexture, topDown, uintptr(unsafe.Pointer(&created)))
	if err != nil {
		return Buffer{}, fmt.Errorf("wrap a texture for the encoder: %w", err)
	}
	wrapped := Buffer{created}
	if err := wrapped.fillCompletely(); err != nil {
		wrapped.Release()
		return Buffer{}, fmt.Errorf("measure a texture for the encoder: %w", err)
	}
	return wrapped, nil
}

func (b Buffer) fillCompletely() error {
	var size uint32
	if err := b.Call(methodGetMaxLength, uintptr(unsafe.Pointer(&size))); err != nil {
		return err
	}
	return b.Call(methodSetCurrentLength, uintptr(size))
}

func (b Buffer) Write(data []byte) error {
	target, _, err := b.lock()
	if err != nil {
		return fmt.Errorf("open a sample for writing: %w", err)
	}
	written := copy(target, data)
	clear(target[written:])
	if err := b.Call(methodUnlock); err != nil {
		return fmt.Errorf("finish writing a sample: %w", err)
	}
	if written < len(data) {
		return fmt.Errorf("sample holds %d of %d bytes", written, len(data))
	}
	return b.Call(methodSetCurrentLength, uintptr(written))
}

func (b Buffer) Copy() ([]byte, error) {
	whole, length, err := b.lock()
	if err != nil {
		return nil, fmt.Errorf("open a sample for reading: %w", err)
	}
	copied := append([]byte(nil), whole[:length]...)
	if err := b.Call(methodUnlock); err != nil {
		return nil, fmt.Errorf("finish reading a sample: %w", err)
	}
	return copied, nil
}

func (b Buffer) lock() (whole []byte, length int, err error) {
	var start *byte
	var size, used uint32
	err = b.Call(methodLock, uintptr(unsafe.Pointer(&start)),
		uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&used)))
	if err != nil {
		return nil, 0, err
	}
	return unsafe.Slice(start, size), int(used), nil
}
