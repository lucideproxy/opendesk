#ifndef OPENDESK_SOUND_SAMPLES_H
#define OPENDESK_SOUND_SAMPLES_H

#include <CoreMedia/CoreMedia.h>
#include <stdbool.h>

typedef struct {
  int channels;
  int sample_rate;
  bool is_planar;
  bool is_integer;
} od_test_format;

CMSampleBufferRef od_test_sample(od_test_format format, const void *data, size_t size, int moments);

#endif
