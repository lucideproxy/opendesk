#ifndef DIDIDESK_MONITOR_H
#define DIDIDESK_MONITOR_H

#include <CoreGraphics/CoreGraphics.h>
#include <stdbool.h>
#include <stdint.h>

typedef struct {
  const char *name;
  uint32_t vendor;
  uint32_t product;
  uint32_t serial;
  uint32_t longest_side_pixels;
} od_monitor_identity;

bool od_monitor_supported(void);
void *od_monitor_create(od_monitor_identity identity);
uint32_t od_monitor_display(void *monitor);
bool od_monitor_apply(void *monitor, int width, int height);
void od_monitor_release(void *monitor);

#endif
