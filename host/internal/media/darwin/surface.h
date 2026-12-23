#ifndef DIDIDESK_SURFACE_H
#define DIDIDESK_SURFACE_H

#include <CoreVideo/CoreVideo.h>

CVReturn od_surface_pool_create(int width, int height, CVPixelBufferPoolRef *pool);
CVReturn od_surface_create(CVPixelBufferPoolRef pool, struct __CVBuffer **surface);

#endif
