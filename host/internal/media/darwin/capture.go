//go:build darwin

package darwin

/*
#include "capture.h"
*/
import "C"

import (
	"context"
	"fmt"
	"runtime/cgo"
	"sync"
	"time"
	"unsafe"

	displaydarwin "github.com/lucideproxy/opendesk/host/internal/display/darwin"
	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/pipeline"
)

var (
	errStoppedByUser = fmt.Errorf("%w: %w", media.ErrUnavailable, media.ErrStoppedByUser)
	errNoDisplay     = fmt.Errorf("%w: no display was found", media.ErrUnavailable)
)

type captureReceiver struct {
	waiting mailbox
	watch   *displayWatch
	stopped chan error
}

type displayCapture interface {
	size() media.Size
	stopped() <-chan error
	change() displayChange
	reconfigure(ctx context.Context, wanted pipeline.Demand, abandon func(error)) error
	detach()
	finish()
}

type screenCapture struct {
	native   unsafe.Pointer
	handle   cgo.Handle
	receiver *captureReceiver
	display  media.Size
	applied  C.od_capture_settings
	pixels   media.Size
	calls    sync.WaitGroup
}

func screenCapturePermitted() bool { return bool(C.od_capture_permitted()) }

func stateOf(shared *displaydarwin.Shared) displayState {
	shown, err := shared.Current()
	if err != nil {
		return displayState{}
	}
	width, height := shown.Pixels()
	return displayState{
		identifier: shown.ID, pixels: media.Size{Width: width, Height: height},
		isVirtual: shown.IsVirtual, revision: shown.Revision,
	}
}

func startScreenCapture(
	shared *displaydarwin.Shared, waiting mailbox, config media.Config, wanted pipeline.Demand,
) (displayCapture, error) {
	watch := newDisplayWatch(func() displayState { return stateOf(shared) })
	expected := watch.expected
	display := C.od_display{
		width: C.int(expected.pixels.Width), height: C.int(expected.pixels.Height),
		has_known_pixels: C.bool(expected.isVirtual),
	}
	if err := captureError(C.od_display_find(C.uint32_t(expected.identifier), &display)); err != nil {
		return nil, fmt.Errorf("find the shared display: %w", err)
	}
	defer C.od_display_release(display)
	receiver := &captureReceiver{waiting: waiting, watch: watch, stopped: make(chan error, 1)}
	capture := &screenCapture{
		handle:   cgo.NewHandle(receiver),
		receiver: receiver,
		display:  media.Size{Width: int(display.width), Height: int(display.height)},
	}
	capture.pixels = pipeline.Fit(capture.display, wanted.Limit, wanted.Area)
	capture.applied = nativeSettings(capture.pixels, wanted.FPS, config.HideCursor)
	failure := C.od_capture_start(display, capture.applied, C.uintptr_t(capture.handle), &capture.native)
	if err := captureError(failure); err != nil {
		capture.handle.Delete()
		return nil, fmt.Errorf("start screen capture: %w", err)
	}
	return capture, nil
}

func (s *screenCapture) size() media.Size { return s.pixels }

func (s *screenCapture) stopped() <-chan error { return s.receiver.stopped }

func (s *screenCapture) change() displayChange { return s.receiver.watch.change() }

func (s *screenCapture) reconfigure(ctx context.Context, wanted pipeline.Demand, abandon func(error)) error {
	settings := nativeSettings(pipeline.Fit(s.display, wanted.Limit, wanted.Area), wanted.FPS, bool(s.applied.hide_cursor))
	if settings == s.applied {
		return nil
	}
	s.calls.Add(1)
	err := pipeline.AwaitDone(ctx, func() error {
		defer s.calls.Done()
		return captureError(C.od_capture_reconfigure(s.native, settings))
	}, abandon)
	if err == nil {
		s.applied = settings
	} else {
		s.applied = C.od_capture_settings{hide_cursor: s.applied.hide_cursor}
	}
	return err
}

func (s *screenCapture) detach() {
	C.od_capture_detach(s.native)
	s.handle.Delete()
}

func (s *screenCapture) finish() {
	C.od_capture_await_stop(s.native)
	s.calls.Wait()
	C.od_capture_release(s.native)
}

//export odPictureCaptured
func odPictureCaptured(receiver C.uintptr_t, buffer *C.struct___CVBuffer, age C.int64_t, shown C.od_geometry) {
	captured := &surface{buffer: buffer}
	receiving := cgo.Handle(receiver).Value().(*captureReceiver)
	receiving.watch.pictureShown(captured.Size(), geometry{
		width:        float64(shown.width),
		height:       float64(shown.height),
		contentScale: float64(shown.content_scale),
		displayScale: float64(shown.display_scale),
	})
	receiving.waiting.Put(picture{Surface: captured, CapturedAt: time.Now().Add(-time.Duration(age))})
}

//export odCaptureStopped
func odCaptureStopped(receiver C.uintptr_t, failure *C.od_failure) {
	select {
	case cgo.Handle(receiver).Value().(*captureReceiver).stopped <- captureError(*failure):
	default:
	}
}

func captureError(failure C.od_failure) error {
	switch failure.kind {
	case C.OD_FAILURE_NONE:
		return nil
	case C.OD_FAILURE_PERMISSION:
		return media.ErrPermission
	case C.OD_FAILURE_STOPPED_BY_USER:
		return errStoppedByUser
	case C.OD_FAILURE_NO_DISPLAY:
		return errNoDisplay
	default:
		return fmt.Errorf("%w: %s", media.ErrUnavailable, C.GoString(&failure.message[0]))
	}
}
