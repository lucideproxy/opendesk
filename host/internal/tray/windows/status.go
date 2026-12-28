//go:build windows

package windows

import (
	"unsafe"

	"github.com/lucideproxy/opendesk/host/internal/tray/panel"
	"github.com/lucideproxy/opendesk/host/internal/tray/windows/draw"
	"github.com/lucideproxy/opendesk/host/internal/tray/windows/layout"
)

const (
	notifyAdd        = 0
	notifyModify     = 1
	notifyDelete     = 2
	notifyTakeFocus  = 3
	notifySetVersion = 4

	hasMessage = 0x01
	hasIcon    = 0x02
	hasTip     = 0x04
	showsTip   = 0x80

	currentBehavior = 4
	statusIconID    = 1
	retryTimer      = 1
	retryInterval   = 2000
	retryLimit      = 30
	taskbarClass    = "Shell_TrayWnd"
)

type statusIcon struct {
	tell       func(message uintptr, details *notifyIcon) (accepted bool)
	window     uintptr
	appearance *appearance
	signal     panel.Signal
	image      uintptr
	drawn      bool
	added      bool
	retries    int
}

func newStatusIcon(window uintptr, shared *appearance) *statusIcon {
	return &statusIcon{tell: tellShell, window: window, appearance: shared}
}

func (s *statusIcon) show(signal panel.Signal) {
	if s.drawn && s.signal == signal {
		return
	}
	s.signal = signal
	s.redraw()
}

func (s *statusIcon) redraw() {
	size := systemMetric(metricSmallIcon, taskbarScale())
	image, err := makeIcon(size, draw.StatusIcon(size, s.signal, s.appearance.status))
	if err != nil {
		return
	}
	previous := s.image
	s.image, s.drawn = image, true
	s.publish()
	if previous != 0 {
		call(destroyIcon, previous)
	}
}

func (s *statusIcon) publish() {
	if s.added {
		s.tell(notifyModify, s.described(hasIcon|hasTip|showsTip))
		return
	}
	details := s.described(hasMessage | hasIcon | hasTip | showsTip)
	s.added = s.tell(notifyAdd, details) || s.tell(notifyModify, details)
	if !s.added {
		call(setTimer, s.window, retryTimer, retryInterval, 0)
		return
	}
	call(killTimer, s.window, retryTimer)
	details.version = currentBehavior
	s.tell(notifySetVersion, details)
}

func (s *statusIcon) tryAgain() {
	if s.retries++; s.retries >= retryLimit {
		call(killTimer, s.window, retryTimer)
	}
	if !s.added {
		s.publish()
	}
}

func (s *statusIcon) comeBack() {
	s.added, s.retries = false, 0
	s.redraw()
}

func (s *statusIcon) focus() { s.tell(notifyTakeFocus, s.described(0)) }

func (s *statusIcon) remove() {
	s.tell(notifyDelete, s.described(0))
	call(killTimer, s.window, retryTimer)
	call(destroyIcon, s.image)
	s.added, s.image = false, 0
}

func (s *statusIcon) described(flags uint32) *notifyIcon {
	details := &notifyIcon{
		size: uint32(unsafe.Sizeof(notifyIcon{})), window: s.window, id: statusIconID,
		flags: flags, callback: statusMessage, icon: s.image,
	}
	copy(details.tip[:len(details.tip)-1], wideText(s.signal.Description))
	return details
}

func tellShell(message uintptr, details *notifyIcon) (accepted bool) {
	return call(notifyIconCall, message, uintptr(unsafe.Pointer(details))) != 0
}

func taskbarScale() layout.Scale {
	return scaleOf(call(findWindow, uintptr(unsafe.Pointer(wide(taskbarClass))), 0))
}
