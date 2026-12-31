#ifndef OPENDESK_SOUND_CAPTURE_H
#define OPENDESK_SOUND_CAPTURE_H

#include <CoreMedia/CoreMedia.h>
#include <stdbool.h>
#include <stdint.h>

typedef enum {
  OD_SOUND_OK,
  OD_SOUND_NOT_PERMITTED,
  OD_SOUND_STOPPED_BY_USER,
  OD_SOUND_FAILED,
} od_sound_outcome;

typedef struct {
  od_sound_outcome outcome;
  char message[256];
} od_sound_result;

typedef struct {
  bool captures_audio;
  bool captures_microphone;
  bool leaves_out_this_app;
  int sample_rate;
  int channels;
  int width;
  int height;
} od_sound_settings;

bool od_sound_permitted(void);
od_sound_settings od_sound_settings_used(void);

void *od_sound_create(uintptr_t receiver);
void od_sound_start(void *capture);
void od_sound_stop(void *capture);

void od_sound_deliver(CMSampleBufferRef sample, uintptr_t receiver);

#endif
