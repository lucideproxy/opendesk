#ifndef DIDIDESK_CAPTURE_H
#define DIDIDESK_CAPTURE_H

#include "geometry.h"

#include <CoreVideo/CoreVideo.h>
#include <stdbool.h>
#include <stdint.h>

typedef enum {
  OD_FAILURE_NONE,
  OD_FAILURE_PERMISSION,
  OD_FAILURE_STOPPED_BY_USER,
  OD_FAILURE_NO_DISPLAY,
  OD_FAILURE_OTHER,
} od_failure_kind;

typedef struct {
  od_failure_kind kind;
  char message[256];
} od_failure;

typedef struct {
  const void *filter;
  uint32_t identifier;
  int width;
  int height;
  bool has_known_pixels;
} od_display;

typedef struct {
  int width;
  int height;
  int fps;
  bool hide_cursor;
} od_capture_settings;

bool od_capture_permitted(void);

od_failure od_display_find(uint32_t identifier, od_display *display);
void od_display_release(od_display display);

od_capture_settings od_configuration_round_trip(od_capture_settings settings);

od_failure od_capture_start(od_display display, od_capture_settings settings, uintptr_t receiver,
                            void **capture);
od_failure od_capture_reconfigure(void *capture, od_capture_settings settings);
void od_capture_detach(void *capture);
void od_capture_await_stop(void *capture);
void od_capture_release(void *capture);

#endif
