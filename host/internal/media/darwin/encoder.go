//go:build darwin

package darwin

/*
#include "encoder.h"
*/
import "C"

import (
	"fmt"
	"log/slog"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/pipeline"
)

type compressionSession struct {
	handle *C.od_encoder
	size   media.Size
}

func newEncoder(settings pipeline.EncoderSettings) (videoEncoder, error) {
	if settings.Profile == media.ProfileBaseline {
		return newCompressionSession(settings, false)
	}
	encoder, err := newCompressionSession(settings, true)
	if err == nil {
		return encoder, nil
	}
	slog.Warn("low latency encoding is unavailable, using the standard encoder", "error", err)
	return newCompressionSession(settings, false)
}

func newCompressionSession(settings pipeline.EncoderSettings, lowLatency bool) (videoEncoder, error) {
	session := &compressionSession{size: settings.Size}
	status := C.od_encoder_create(C.od_encoder_settings{
		width:       C.int(settings.Size.Width),
		height:      C.int(settings.Size.Height),
		fps:         C.int(pipeline.AllowedFrameRate(settings.Size, settings.FPS)),
		kbps:        C.int(settings.Kbps),
		baseline:    C.bool(settings.Profile == media.ProfileBaseline),
		low_latency: C.bool(lowLatency),
	}, &session.handle)
	if err := encoderError("create encoder", status); err != nil {
		return nil, err
	}
	kind := "unknown"
	switch C.od_encoder_acceleration(session.handle) {
	case 0:
		kind = "software"
	case 1:
		kind = "hardware"
	}
	slog.Info("encoding video", "encoder", "VideoToolbox", "acceleration", kind, "low latency", lowLatency,
		"width", settings.Size.Width, "height", settings.Size.Height, "fps", pipeline.AllowedFrameRate(settings.Size, settings.FPS))
	return session, nil
}

func (s *compressionSession) Encode(shown *surface, forceKeyframe bool) (pipeline.AccessUnit, error) {
	var unit C.od_access_unit
	status := C.od_encoder_encode(s.handle, shown.buffer, C.bool(forceKeyframe), &unit)
	if err := encoderError("encode picture", status); err != nil {
		return pipeline.AccessUnit{}, err
	}
	if unit.unit_bytes == 0 {
		return pipeline.AccessUnit{}, nil
	}
	data := make([]byte, int(unit.parameter_bytes+unit.unit_bytes))
	status = C.od_encoder_copy(s.handle, (*C.uint8_t)(&data[0]), unit)
	if err := encoderError("copy encoded picture", status); err != nil {
		return pipeline.AccessUnit{}, err
	}
	if err := replaceLengthsWithStartCodes(data[unit.parameter_bytes:]); err != nil {
		return pipeline.AccessUnit{}, err
	}
	return pipeline.AccessUnit{Data: data, Keyframe: bool(unit.keyframe)}, nil
}

func (s *compressionSession) SetRate(kbps, fps int) error {
	allowed := pipeline.AllowedFrameRate(s.size, fps)
	return encoderError("set encoder rate", C.od_encoder_set_rate(s.handle, C.int(kbps), C.int(allowed)))
}

func (s *compressionSession) Close() { C.od_encoder_destroy(s.handle) }

func encoderError(action string, status C.OSStatus) error {
	if status == 0 {
		return nil
	}
	return fmt.Errorf("%s: VideoToolbox status %d", action, int(status))
}
