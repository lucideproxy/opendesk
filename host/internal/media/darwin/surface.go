//go:build darwin

package darwin

/*
#include "surface.h"
*/
import "C"

import (
	"fmt"
	"unsafe"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/pipeline"
)

type surface struct {
	buffer *C.struct___CVBuffer
}

func (s *surface) Size() media.Size {
	return media.Size{
		Width:  int(C.CVPixelBufferGetWidth(s.buffer)),
		Height: int(C.CVPixelBufferGetHeight(s.buffer)),
	}
}

func (s *surface) Paint(draw func(pixels []byte, stride int)) error {
	if status := C.CVPixelBufferLockBaseAddress(s.buffer, 0); status != C.kCVReturnSuccess {
		return fmt.Errorf("lock pixel buffer: status %d", int(status))
	}
	stride := int(C.CVPixelBufferGetBytesPerRow(s.buffer))
	height := int(C.CVPixelBufferGetHeight(s.buffer))
	draw(unsafe.Slice((*byte)(C.CVPixelBufferGetBaseAddress(s.buffer)), stride*height), stride)
	if status := C.CVPixelBufferUnlockBaseAddress(s.buffer, 0); status != C.kCVReturnSuccess {
		return fmt.Errorf("unlock pixel buffer: status %d", int(status))
	}
	return nil
}

func (s *surface) Release() { C.CVPixelBufferRelease(s.buffer) }

type surfacePool struct {
	pool C.CVPixelBufferPoolRef
}

func newSurfacePool(size media.Size) (pipeline.CanvasPool[*surface], error) {
	pool := &surfacePool{}
	if status := C.od_surface_pool_create(C.int(size.Width), C.int(size.Height), &pool.pool); status != C.kCVReturnSuccess {
		return nil, fmt.Errorf("create pixel buffer pool: status %d", int(status))
	}
	return pool, nil
}

func (p *surfacePool) Take() (*surface, error) {
	taken := &surface{}
	if status := C.od_surface_create(p.pool, &taken.buffer); status != C.kCVReturnSuccess {
		return nil, fmt.Errorf("create pixel buffer: status %d", int(status))
	}
	return taken, nil
}

func (p *surfacePool) Release() { C.CVPixelBufferPoolRelease(p.pool) }
