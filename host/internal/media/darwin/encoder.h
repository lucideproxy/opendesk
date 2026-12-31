#ifndef OPENDESK_ENCODER_H
#define OPENDESK_ENCODER_H

#include <CoreVideo/CoreVideo.h>
#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

typedef struct od_encoder od_encoder;

typedef struct {
  int width;
  int height;
  int fps;
  int kbps;
  bool baseline;
  bool low_latency;
} od_encoder_settings;

typedef struct {
  size_t parameter_bytes;
  size_t unit_bytes;
  bool keyframe;
} od_access_unit;

OSStatus od_encoder_create(od_encoder_settings settings, od_encoder **created);
int od_encoder_acceleration(od_encoder *encoder);
OSStatus od_encoder_set_rate(od_encoder *encoder, int kbps, int fps);
OSStatus od_encoder_encode(od_encoder *encoder, CVPixelBufferRef surface, bool force_keyframe,
                           od_access_unit *unit);
OSStatus od_encoder_copy(od_encoder *encoder, uint8_t *destination, od_access_unit unit);
void od_encoder_destroy(od_encoder *encoder);

#endif
