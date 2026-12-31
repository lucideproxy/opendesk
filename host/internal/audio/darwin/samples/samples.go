//go:build darwin

package samples

/*
#cgo CFLAGS: -mmacosx-version-min=13.0 -fobjc-arc -Wall
#cgo LDFLAGS: -framework CoreFoundation -framework CoreMedia -framework CoreAudio
#include "samples.h"
*/
import "C"

import (
	"errors"
	"unsafe"
)

type Format struct {
	Channels   int
	SampleRate int
	IsPlanar   bool
	IsInteger  bool
}

type Sample struct{ buffer C.CMSampleBufferRef }

func New(format Format, values []float32) (*Sample, error) {
	bytesPerValue := 4
	if format.IsInteger {
		bytesPerValue = 2
	}
	buffer := C.od_test_sample(C.od_test_format{
		channels: C.int(format.Channels), sample_rate: C.int(format.SampleRate),
		is_planar: C.bool(format.IsPlanar), is_integer: C.bool(format.IsInteger),
	}, unsafe.Pointer(&values[0]), C.size_t(len(values)*bytesPerValue), C.int(len(values)/format.Channels))
	if buffer == 0 {
		return nil, errors.New("macOS refused to make the sound sample")
	}
	return &Sample{buffer: buffer}, nil
}

func (s *Sample) Reference() uintptr { return uintptr(s.buffer) }

func (s *Sample) Release() { C.CFRelease(C.CFTypeRef(s.buffer)) }
