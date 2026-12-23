#ifndef DIDIDESK_DECODE_H
#define DIDIDESK_DECODE_H

#include <CoreMedia/CoreMedia.h>
#include <VideoToolbox/VideoToolbox.h>

typedef struct {
  VTDecompressionSessionRef session;
  CMVideoFormatDescriptionRef format;
  CVPixelBufferRef output;
  OSStatus output_status;
} od_decoder;

OSStatus od_decoder_configure(od_decoder *decoder, const uint8_t *sps, size_t sps_length,
                              const uint8_t *pps, size_t pps_length);
OSStatus od_decoder_decode(od_decoder *decoder, const uint8_t *units, size_t length, int *width,
                           int *height);
OSStatus od_decoder_copy_luma(od_decoder *decoder, uint8_t *destination);
void od_decoder_reset(od_decoder *decoder);

#endif
