//go:build darwin

package darwin

/*
#include "capture.h"
*/
import "C"

import (
	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/pipeline"
)

func nativeSettings(size media.Size, fps int, hideCursor bool) C.od_capture_settings {
	return C.od_capture_settings{
		width:       C.int(size.Width),
		height:      C.int(size.Height),
		fps:         C.int(pipeline.AllowedFrameRate(size, fps)),
		hide_cursor: C.bool(hideCursor),
	}
}

func appliedConfiguration(size media.Size, config media.Config) media.Config {
	applied := C.od_configuration_round_trip(nativeSettings(size, config.FPS, config.HideCursor))
	return media.Config{
		MaxSize:    media.Size{Width: int(applied.width), Height: int(applied.height)},
		FPS:        int(applied.fps),
		HideCursor: bool(applied.hide_cursor),
	}
}
