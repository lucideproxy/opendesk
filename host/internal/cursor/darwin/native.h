#ifndef DIDIDESK_CURSOR_H
#define DIDIDESK_CURSOR_H

#include <CoreGraphics/CoreGraphics.h>
#include <stdbool.h>
#include <stdint.h>

typedef struct {
  double width;
  double height;
  double hotspotX;
  double hotspotY;
  int pixelWidth;
  int pixelHeight;
} CursorImage;

typedef enum { CursorRead, CursorMissing, CursorNotDrawn } CursorStatus;

CursorStatus od_cursor_read(CursorImage *image, uint8_t *pixels, int maxPixelSide);
bool od_cursor_visible(void);
bool od_cursor_location(CGPoint *location);
bool od_cursor_scale(const uint8_t *source, int sourceWidth, int sourceHeight, uint8_t *target,
                     int targetWidth, int targetHeight);

#endif
