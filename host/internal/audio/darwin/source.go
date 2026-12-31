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

const startTimeout = 8 * time.Second

var (
	errUnreadable = errors.New("macOS delivered sound in an unknown format")
	errNoAnswer   = errors.New("macOS did not start listening in time")
)

type Source struct{}

var _ audio.Source = Source{}

type receiver struct {
	deliver func(audio.Block)
	started chan struct{}
	stopped chan error
}

func newReceiver(deliver func(audio.Block)) *receiver {
	return &receiver{deliver: deliver, started: make(chan struct{}, 1), stopped: make(chan error, 1)}
}

func (Source) Capture(ctx context.Context, deliver func(audio.Block)) error {
	if !bool(C.od_sound_permitted()) {
		return audio.ErrPermission
	}
	receiving := newReceiver(deliver)
	handle := cgo.NewHandle(receiving)
	defer handle.Delete()
	capture := C.od_sound_create(C.uintptr_t(handle))
	C.od_sound_start(capture)
	err := receiving.wait(ctx)
	C.od_sound_stop(capture)
	if err = receiving.reason(ctx, err); err != nil {
		return fmt.Errorf("listen to the computer's sound: %w", err)
	}
	return nil
}

func (r *receiver) wait(ctx context.Context) error {
	patience := time.NewTimer(startTimeout)
	defer patience.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-r.started:
			patience.Stop()
		case err := <-r.stopped:
			return err
		case <-patience.C:
			return errNoAnswer
		}
	}
}

func (r *receiver) reason(ctx context.Context, err error) error {
	if err == nil {
		select {
		case err = <-r.stopped:
		default:
		}
	}
	if ctx.Err() != nil && !errors.Is(err, audio.ErrStopped) {
		return nil
	}
	return err
}

func (r *receiver) stop(err error) {
	select {
	case r.stopped <- err:
	default:
	}
}

//export odSoundStarted
func odSoundStarted(handle C.uintptr_t) {
	cgo.Handle(handle).Value().(*receiver).started <- struct{}{}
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
