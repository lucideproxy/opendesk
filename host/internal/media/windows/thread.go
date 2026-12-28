//go:build windows

package windows

import (
	"log/slog"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	multimedia          = windows.NewLazySystemDLL("avrt.dll")
	joinMultimediaTask  = multimedia.NewProc("AvSetMmThreadCharacteristicsW")
	leaveMultimediaTask = multimedia.NewProc("AvRevertMmThreadCharacteristics")
	captureTask         = windows.StringToUTF16Ptr("Capture")
)

func hurryThread() (relax func()) {
	if err := joinMultimediaTask.Find(); err != nil {
		slog.Debug("video threads keep their usual priority", "error", err)
		return func() {}
	}
	var group uint32
	task, _, err := joinMultimediaTask.Call(uintptr(unsafe.Pointer(captureTask)), uintptr(unsafe.Pointer(&group)))
	if task == 0 {
		slog.Debug("video threads keep their usual priority", "error", err)
		return func() {}
	}
	return func() {
		if done, _, err := leaveMultimediaTask.Call(task); done == 0 {
			slog.Debug("a video thread keeps its higher priority", "error", err)
		}
	}
}
