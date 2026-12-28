//go:build windows

package graphics

import (
	"errors"
	"fmt"
	"time"
	"unsafe"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/win32"
)

const (
	methodDuplicate           = 22
	methodDescribeDuplication = 7
	methodAcquireFrame        = 8
	methodPointerShape        = 11
	methodReleaseFrame        = 14
)

var errNothingDuplicated = errors.New("Windows returned no duplicate of the screen")

type Duplication struct {
	*win32.Object
	QuarterTurns int
}

type duplicationDescription struct {
	width, height  uint32
	refreshRate    [2]uint32
	format         uint32
	scanlineOrder  uint32
	scaling        uint32
	rotation       uint32
	inSystemMemory int32
}

type Frame struct {
	Desktop *win32.Object
	Size    media.Size
	Info    FrameInfo
}

type FrameInfo struct {
	PresentedAt      int64
	PointerChangedAt int64
	Accumulated      uint32
	coalesced        int32
	masked           int32
	PointerX         int32
	PointerY         int32
	PointerVisible   int32
	metadataSize     uint32
	PointerShapeSize uint32
}

type PointerShape struct {
	Kind          uint32
	Width, Height uint32
	Stride        uint32
	HotX, HotY    int32
}

func (d *Device) Duplicate(display string) (*Duplication, error) {
	output, err := outputNamed(d.Adapter.Object, display)
	if err != nil {
		return nil, fmt.Errorf("find %s: %w", display, err)
	}
	defer output.Release()
	duplicable, err := output.As(&interfaceOutput)
	if err != nil {
		return nil, fmt.Errorf("prepare %s for sharing: %w", display, err)
	}
	defer duplicable.Release()
	var made *win32.Object
	err = duplicable.Call(methodDuplicate, uintptr(unsafe.Pointer(d.Object)), uintptr(unsafe.Pointer(&made)))
	if err != nil {
		return nil, fmt.Errorf("duplicate %s: %w", display, err)
	}
	if made == nil {
		return nil, errNothingDuplicated
	}
	var description duplicationDescription
	made.Value(methodDescribeDuplication, uintptr(unsafe.Pointer(&description)))
	return &Duplication{Object: made, QuarterTurns: quarterTurns(description.rotation)}, nil
}

func quarterTurns(rotation uint32) int {
	const upright = 1
	return int(max(rotation, upright)-upright) % 4
}

func (d *Duplication) Acquire(wait time.Duration) (Frame, error) {
	var frame Frame
	var resource *win32.Object
	err := d.Call(methodAcquireFrame, uintptr(wait/time.Millisecond),
		uintptr(unsafe.Pointer(&frame.Info)), uintptr(unsafe.Pointer(&resource)))
	if err != nil {
		return Frame{}, err
	}
	defer resource.Release()
	frame.Desktop, err = resource.As(&interfaceTexture)
	if err != nil {
		return Frame{}, fmt.Errorf("open the shared screen: %w", err)
	}
	frame.Size = sizeOf(frame.Desktop)
	return frame, nil
}

func (d *Duplication) ReleaseFrame() error { return d.Call(methodReleaseFrame) }

func (d *Duplication) PointerShape(size uint32) (PointerShape, []byte, error) {
	var shape PointerShape
	var needed uint32
	pixels := make([]byte, size)
	err := d.Call(methodPointerShape, uintptr(size), uintptr(unsafe.Pointer(unsafe.SliceData(pixels))),
		uintptr(unsafe.Pointer(&needed)), uintptr(unsafe.Pointer(&shape)))
	if err != nil {
		return PointerShape{}, nil, fmt.Errorf("read the shape of the pointer: %w", err)
	}
	return shape, pixels, nil
}
