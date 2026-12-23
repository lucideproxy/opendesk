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
)

type encoderSettings struct {
	size    media.Size
	fps     int
	kbps    int
	profile media.Profile
}

type accessUnit struct {
	data     []byte
	keyframe bool
}

func (u accessUnit) dropped() bool { return len(u.data) == 0 }

type videoEncoder interface {
	encode(picture *surface, forceKeyframe bool) (accessUnit, error)
	setRate(kbps, fps int) error
	close()
}

type encoderFactory func(encoderSettings) (videoEncoder, error)

type compressionSession struct {
	handle *C.od_encoder
	size   media.Size
}

func newEncoder(settings encoderSettings) (videoEncoder, error) {
	if settings.profile == media.ProfileBaseline {
		return newCompressionSession(settings, false)
	}
	encoder, err := newCompressionSession(settings, true)
	if err == nil {
		return encoder, nil
	}
	slog.Warn("low latency encoding is unavailable, using the standard encoder", "error", err)
	return newCompressionSession(settings, false)
}

func newCompressionSession(settings encoderSettings, lowLatency bool) (videoEncoder, error) {
	session := &compressionSession{size: settings.size}
	status := C.od_encoder_create(C.od_encoder_settings{
		width:       C.int(settings.size.Width),
		height:      C.int(settings.size.Height),
		fps:         C.int(allowedFrameRate(settings.size, settings.fps)),
		kbps:        C.int(settings.kbps),
		baseline:    C.bool(settings.profile == media.ProfileBaseline),
		low_latency: C.bool(lowLatency),
	}, &session.handle)
	if err := encoderError("create encoder", status); err != nil {
		return nil, err
	}
	return session, nil
}

func (s *compressionSession) encode(picture *surface, forceKeyframe bool) (accessUnit, error) {
	var unit C.od_access_unit
	status := C.od_encoder_encode(s.handle, picture.buffer, C.bool(forceKeyframe), &unit)
	if err := encoderError("encode picture", status); err != nil {
		return accessUnit{}, err
	}
	if unit.unit_bytes == 0 {
		return accessUnit{}, nil
	}
	data := make([]byte, int(unit.parameter_bytes+unit.unit_bytes))
	status = C.od_encoder_copy(s.handle, (*C.uint8_t)(&data[0]), unit)
	if err := encoderError("copy encoded picture", status); err != nil {
		return accessUnit{}, err
	}
	if err := replaceLengthsWithStartCodes(data[unit.parameter_bytes:]); err != nil {
		return accessUnit{}, err
	}
	return accessUnit{data: data, keyframe: bool(unit.keyframe)}, nil
}

func (s *compressionSession) setRate(kbps, fps int) error {
	allowed := allowedFrameRate(s.size, fps)
	return encoderError("set encoder rate", C.od_encoder_set_rate(s.handle, C.int(kbps), C.int(allowed)))
}

func (s *compressionSession) close() { C.od_encoder_destroy(s.handle) }

func encoderError(action string, status C.OSStatus) error {
	if status == 0 {
		return nil
	}
	return fmt.Errorf("%s: VideoToolbox status %d", action, int(status))
}
