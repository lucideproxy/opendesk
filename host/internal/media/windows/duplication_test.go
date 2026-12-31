//go:build windows

package windows

import (
	"testing"
	"time"
	"unsafe"

	"github.com/lucideproxy/opendesk/host/internal/media/bgra"
	"github.com/lucideproxy/opendesk/host/internal/media/windows/comtest"
	"github.com/lucideproxy/opendesk/host/internal/media/windows/graphics"
	"github.com/lucideproxy/opendesk/host/internal/win32"
)

const invalidCall win32.Result = 0x887a0001

const keep = 1

type pointerShape struct {
	layout bgra.PointerLayout
	pixels []byte
}

type update struct {
	screen      *graphics.Texture
	presented   bool
	accumulated uint32
	pointer     *pointerPlace
	shape       *pointerShape
	failure     win32.Result
}

type pointerPlace struct {
	x, y    int
	visible bool
}

type fakeDuplication struct {
	comtest.Object
	clock    counter
	updates  []update
	shown    *graphics.Texture
	shape    *pointerShape
	acquired int
	released int
	refused  int
	waits    []time.Duration
}

var duplicationMethods = comtest.NewTable(map[int]any{
	8:  (*fakeDuplication).acquire,
	11: (*fakeDuplication).describePointer,
	14: (*fakeDuplication).releaseFrame,
})

func newFakeDuplication(updates ...update) *fakeDuplication {
	return &fakeDuplication{clock: newCounter(), updates: updates}
}

func (f *fakeDuplication) acquire(wait uint32, info *graphics.FrameInfo, resource **win32.Object) uintptr {
	f.waits = append(f.waits, time.Duration(wait)*time.Millisecond)
	if f.acquired != f.released {
		f.refused++
		return uintptr(invalidCall)
	}
	if len(f.updates) == 0 {
		return uintptr(graphics.ErrTimeout)
	}
	next := f.updates[0]
	f.updates = f.updates[1:]
	if next.failure != 0 {
		return uintptr(next.failure)
	}
	if next.screen != nil {
		f.shown = next.screen
	}
	*info = graphics.FrameInfo{Accumulated: next.accumulated}
	if next.presented {
		info.PresentedAt = f.clock.now()
	}
	if next.pointer != nil {
		info.PointerChangedAt = f.clock.now()
		info.PointerX, info.PointerY = int32(next.pointer.x), int32(next.pointer.y)
		if next.pointer.visible {
			info.PointerVisible = 1
		}
	}
	if next.shape != nil {
		f.shape = next.shape
		info.PointerShapeSize = uint32(len(next.shape.pixels))
	}
	f.shown.Value(keep)
	*resource = f.shown.Object
	f.acquired++
	return comtest.Succeeded
}

func (f *fakeDuplication) describePointer(room uint32, pixels *byte, needed *uint32, shape *graphics.PointerShape) uintptr {
	*needed = uint32(len(f.shape.pixels))
	copy(unsafe.Slice(pixels, room), f.shape.pixels)
	*shape = graphics.PointerShape{
		Kind: uint32(f.shape.layout.Kind), Width: uint32(f.shape.layout.Width),
		Height: uint32(f.shape.layout.Height), Stride: uint32(f.shape.layout.Stride),
	}
	return comtest.Succeeded
}

func (f *fakeDuplication) releaseFrame() uintptr {
	if f.acquired == f.released {
		f.refused++
		return uintptr(invalidCall)
	}
	f.released++
	return comtest.Succeeded
}

func (f *fakeDuplication) assertEnded(t *testing.T) {
	t.Helper()
	if f.References() != 0 || f.acquired != f.released || f.refused != 0 {
		t.Fatalf("%d references are left, %d of %d frames were released, %d calls came at the wrong time",
			f.References(), f.released, f.acquired, f.refused)
	}
}
