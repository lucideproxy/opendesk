//go:build darwin

package darwin

/*
#cgo CFLAGS: -mmacosx-version-min=13.0 -fobjc-arc -Wall
#cgo LDFLAGS: -framework Foundation -framework CoreGraphics
#include <stdlib.h>
#include "monitor.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"time"
	"unsafe"

	"github.com/lucideproxy/opendesk/host/internal/display"
)

const (
	monitorName       = "Dididesk"
	monitorVendor     = 0x4f44
	monitorProduct    = 1
	monitorSerial     = 1
	longestSidePixels = 5120

	applyAttempts   = 10
	applyPause      = 10 * time.Millisecond
	removalLimit    = time.Second
	removalInterval = 10 * time.Millisecond
)

var (
	errUnsupported = errors.New("this version of macOS has no virtual displays")
	errRefused     = errors.New("macOS refused the virtual display")
	errStillThere  = errors.New("macOS did not remove the virtual display")
)

type monitor struct {
	shared *Shared
	native unsafe.Pointer
	id     uint32
}

func (s *Shared) OpenMonitor(size display.Size) (display.Monitor, error) {
	if !C.od_monitor_supported() {
		return nil, errUnsupported
	}
	defer s.rearrange()()
	native := createNative()
	if native == nil {
		return nil, errRefused
	}
	created := &monitor{shared: s, native: native, id: uint32(C.od_monitor_display(native))}
	if err := created.show(size); err != nil {
		return nil, errors.Join(err, created.release())
	}
	return created, nil
}

func createNative() unsafe.Pointer {
	name := C.CString(monitorName)
	defer C.free(unsafe.Pointer(name))
	return C.od_monitor_create(C.od_monitor_identity{
		name: name, vendor: monitorVendor, product: monitorProduct, serial: monitorSerial,
		longest_side_pixels: longestSidePixels,
	})
}

func (m *monitor) Resize(size display.Size) error {
	defer m.shared.rearrange()()
	return m.show(size)
}

func (m *monitor) show(size display.Size) error {
	for attempt := range applyAttempts {
		if m.id == 0 || !C.od_monitor_apply(m.native, C.int(size.Width), C.int(size.Height)) {
			return errRefused
		}
		if m.shared.screens.bounds(m.id).isSized(size) {
			m.shared.use(m.id, size)
			return nil
		}
		time.Sleep(time.Duration(attempt) * applyPause)
	}
	shown := m.shared.screens.bounds(m.id)
	return fmt.Errorf("macOS shows the virtual display at %gx%g instead of %dx%d",
		shown.width, shown.height, size.Width, size.Height)
}

func (m *monitor) Close() error {
	defer m.shared.rearrange()()
	m.shared.use(0, display.Size{})
	return m.release()
}

func (m *monitor) release() error {
	C.od_monitor_release(m.native)
	m.native = nil
	for deadline := time.Now().Add(removalLimit); m.isPresent(); time.Sleep(removalInterval) {
		if time.Now().After(deadline) {
			return errStillThere
		}
	}
	return nil
}

func (m *monitor) isPresent() bool { return m.id != 0 && !m.shared.screens.bounds(m.id).isEmpty() }
