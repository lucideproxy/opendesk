//go:build darwin

package darwin

/*
#include "capture.h"
*/
import "C"

import (
	"context"
	"errors"
	"fmt"
	"runtime/cgo"
	"time"
	"unsafe"

	"github.com/lucideproxy/opendesk/host/internal/audio"
)

var errUnreadable = errors.New("macOS delivered sound in an unknown format")

type Source struct{}

var _ audio.Source = Source{}

type receiver struct {
	deliver func(audio.Block)
	stopped chan error
}

func (Source) Capture(ctx context.Context, deliver func(audio.Block)) error {
	if !bool(C.od_sound_permitted()) {
		return audio.ErrPermission
	}
	receiving := &receiver{deliver: deliver, stopped: make(chan error, 1)}
	handle := cgo.NewHandle(receiving)
	defer handle.Delete()
	var capture unsafe.Pointer
	if err := failure(C.od_sound_start(C.uintptr_t(handle), &capture)); err != nil {
		return fmt.Errorf("listen to the computer's sound: %w", err)
	}
	defer C.od_sound_stop(capture)
	select {
	case <-ctx.Done():
		return nil
	case err := <-receiving.stopped:
		return err
	}
}

func (r *receiver) stop(err error) {
	select {
	case r.stopped <- err:
	default:
	}
}

//export odSoundCaptured
func odSoundCaptured(handle C.uintptr_t, left, right *C.float, stride, moments C.int) {
	length := (int(moments)-1)*int(stride) + 1
	cgo.Handle(handle).Value().(*receiver).deliver(audio.Block{
		Samples: interleave(floats(left, length), floats(right, length), int(stride)), EndedAt: time.Now(),
	})
}

//export odSoundUnreadable
func odSoundUnreadable(handle C.uintptr_t) {
	cgo.Handle(handle).Value().(*receiver).stop(errUnreadable)
}

//export odSoundStopped
func odSoundStopped(handle C.uintptr_t, result *C.od_sound_result) {
	cgo.Handle(handle).Value().(*receiver).stop(failure(*result))
}

func floats(first *C.float, length int) []float32 {
	return unsafe.Slice((*float32)(unsafe.Pointer(first)), length)
}

func failure(result C.od_sound_result) error {
	switch result.outcome {
	case C.OD_SOUND_OK:
		return nil
	case C.OD_SOUND_NOT_PERMITTED:
		return audio.ErrPermission
	case C.OD_SOUND_STOPPED_BY_USER:
		return audio.ErrStopped
	default:
		return errors.New(C.GoString(&result.message[0]))
	}
}
