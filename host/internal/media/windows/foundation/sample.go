//go:build windows

package foundation

import (
	"errors"
	"fmt"
	"time"
	"unsafe"

	"github.com/lucideproxy/opendesk/host/internal/win32"
)

const (
	methodKeep              = 1
	methodRelease           = 2
	methodGetSampleTime     = 35
	methodSetSampleTime     = 36
	methodSetSampleDuration = 38
	methodMergeBuffers      = 41
	methodAddBuffer         = 42

	tick = 100 * time.Nanosecond
)

type Sample struct{ Attributes }

func NewSample(content Buffer) (Sample, error) {
	created, err := create(createSample, "sample")
	if err != nil {
		return Sample{}, err
	}
	sample := Sample{Attributes{created}}
	if err := sample.Call(methodAddBuffer, uintptr(unsafe.Pointer(content.Object))); err != nil {
		sample.Release()
		return Sample{}, fmt.Errorf("fill a sample: %w", err)
	}
	return sample, nil
}

func (s Sample) Keep() Sample {
	s.Value(methodKeep)
	return s
}

func (s Sample) Users() int {
	s.Value(methodKeep)
	return int(uint32(s.Value(methodRelease)))
}

func (s Sample) Schedule(at, duration time.Duration) error {
	return errors.Join(
		s.Call(methodSetSampleTime, uintptr(at/tick)),
		s.Call(methodSetSampleDuration, uintptr(duration/tick)),
	)
}

func (s Sample) Time() (time.Duration, error) {
	var ticks int64
	if err := s.Call(methodGetSampleTime, uintptr(unsafe.Pointer(&ticks))); err != nil {
		return 0, fmt.Errorf("read the time of a sample: %w", err)
	}
	return time.Duration(ticks) * tick, nil
}

func (s Sample) Bytes() ([]byte, error) {
	var merged *win32.Object
	if err := s.Call(methodMergeBuffers, uintptr(unsafe.Pointer(&merged))); err != nil {
		return nil, fmt.Errorf("open a sample: %w", err)
	}
	defer merged.Release()
	return Buffer{merged}.Copy()
}
