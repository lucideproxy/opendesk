//go:build darwin

package darwin

/*
#include "capture.h"
*/
import "C"

import "runtime/cgo"

type settings struct {
	capturesSound      bool
	capturesMicrophone bool
	leavesOutThisApp   bool
	sampleRate         int
	channels           int
	width, height      int
}

func settingsUsed() settings {
	used := C.od_sound_settings_used()
	return settings{
		capturesSound: bool(used.captures_audio), capturesMicrophone: bool(used.captures_microphone),
		leavesOutThisApp: bool(used.leaves_out_this_app), sampleRate: int(used.sample_rate),
		channels: int(used.channels), width: int(used.width), height: int(used.height),
	}
}

func (r *receiver) abandonBeforeTheStart() {
	handle := cgo.NewHandle(r)
	defer handle.Delete()
	C.od_sound_stop(C.od_sound_create(C.uintptr_t(handle)))
}

func (r *receiver) accept(sample uintptr) {
	handle := cgo.NewHandle(r)
	defer handle.Delete()
	C.od_sound_deliver(C.CMSampleBufferRef(sample), C.uintptr_t(handle))
}
