#include "encoder.h"

#import <CoreMedia/CoreMedia.h>
#import <Foundation/Foundation.h>
#import <VideoToolbox/VideoToolbox.h>

static const uint8_t start_code[] = {0, 0, 0, 1};
static const int unit_length_bytes = 4;
static const double peak_to_average = 1.5;

struct od_encoder {
  VTCompressionSessionRef session;
  bool low_latency;
  OSStatus output_status;
  CMSampleBufferRef output;
};

static void replace_output(od_encoder *encoder, OSStatus status, CMSampleBufferRef sample) {
  if (encoder->output)
    CFRelease(encoder->output);
  encoder->output = sample ? (CMSampleBufferRef)CFRetain(sample) : NULL;
  encoder->output_status = status;
}

static void receive_output(void *context, void *frame, OSStatus status, VTEncodeInfoFlags flags,
                           CMSampleBufferRef sample) {
  replace_output(context, status, sample);
}

static OSStatus set_property(od_encoder *encoder, CFStringRef key, CFTypeRef value) {
  return VTSessionSetProperty(encoder->session, key, value);
}

static OSStatus set_optional_property(od_encoder *encoder, CFStringRef key, CFTypeRef value) {
  OSStatus status = set_property(encoder, key, value);
  return status == kVTPropertyNotSupportedErr ? noErr : status;
}

static OSStatus configure(od_encoder *encoder, od_encoder_settings settings) {
  CFStringRef profile = settings.baseline ? kVTProfileLevel_H264_ConstrainedBaseline_AutoLevel
                                          : kVTProfileLevel_H264_High_AutoLevel;
  OSStatus status = set_property(encoder, kVTCompressionPropertyKey_ProfileLevel, profile);
  if (!status)
    status = set_property(encoder, kVTCompressionPropertyKey_RealTime, kCFBooleanTrue);
  if (!status)
    status = set_property(encoder, kVTCompressionPropertyKey_AllowFrameReordering, kCFBooleanFalse);
  if (!status)
    status = set_property(encoder, kVTCompressionPropertyKey_MaxKeyFrameInterval,
                          (__bridge CFTypeRef) @(INT32_MAX));
  if (!status)
    status = set_optional_property(
        encoder, kVTCompressionPropertyKey_PrioritizeEncodingSpeedOverQuality, kCFBooleanTrue);
  if (!status)
    status = set_optional_property(encoder, kVTCompressionPropertyKey_ColorPrimaries,
                                   kCVImageBufferColorPrimaries_ITU_R_709_2);
  if (!status)
    status = set_optional_property(encoder, kVTCompressionPropertyKey_TransferFunction,
                                   kCVImageBufferTransferFunction_sRGB);
  if (!status)
    status = set_optional_property(encoder, kVTCompressionPropertyKey_YCbCrMatrix,
                                   kCVImageBufferYCbCrMatrix_ITU_R_709_2);
  if (!status)
    status = od_encoder_set_rate(encoder, settings.kbps, settings.fps);
  if (!status)
    status = VTCompressionSessionPrepareToEncodeFrames(encoder->session);
  return status;
}

OSStatus od_encoder_create(od_encoder_settings settings, od_encoder **created) {
  @autoreleasepool {
    od_encoder *encoder = calloc(1, sizeof(od_encoder));
    if (!encoder)
      return kVTAllocationFailedErr;
    encoder->low_latency = settings.low_latency;
    NSDictionary *specification =
        settings.low_latency
            ? @{(id)kVTVideoEncoderSpecification_EnableLowLatencyRateControl : @YES}
            : @{};
    OSStatus status =
        VTCompressionSessionCreate(kCFAllocatorDefault, settings.width, settings.height,
                                   kCMVideoCodecType_H264, (__bridge CFDictionaryRef)specification,
                                   NULL, NULL, receive_output, encoder, &encoder->session);
    if (!status)
      status = configure(encoder, settings);
    if (status) {
      od_encoder_destroy(encoder);
      return status;
    }
    *created = encoder;
    return noErr;
  }
}

int od_encoder_acceleration(od_encoder *encoder) {
  CFTypeRef value = NULL;
  OSStatus status = VTSessionCopyProperty(
      encoder->session, kVTCompressionPropertyKey_UsingHardwareAcceleratedVideoEncoder,
      kCFAllocatorDefault, &value);
  if (status || !value)
    return -1;
  int accelerated = CFEqual(value, kCFBooleanTrue);
  CFRelease(value);
  return accelerated;
}

OSStatus od_encoder_set_rate(od_encoder *encoder, int kbps, int fps) {
  @autoreleasepool {
    int64_t bits_per_second = (int64_t)kbps * 1000;
    OSStatus status = set_property(encoder, kVTCompressionPropertyKey_AverageBitRate,
                                   (__bridge CFTypeRef) @(bits_per_second));
    if (!status && !encoder->low_latency) {
      NSArray *peak = @[ @((int64_t)(bits_per_second / 8 * peak_to_average)), @1.0 ];
      status = set_optional_property(encoder, kVTCompressionPropertyKey_DataRateLimits,
                                     (__bridge CFTypeRef)peak);
    }
    if (!status)
      status = set_optional_property(encoder, kVTCompressionPropertyKey_ExpectedFrameRate,
                                     (__bridge CFTypeRef) @(fps));
    return status;
  }
}

static void label_colors(CVPixelBufferRef surface) {
  CVBufferSetAttachment(surface, kCVImageBufferColorPrimariesKey,
                        kCVImageBufferColorPrimaries_ITU_R_709_2,
                        kCVAttachmentMode_ShouldPropagate);
  CVBufferSetAttachment(surface, kCVImageBufferTransferFunctionKey,
                        kCVImageBufferTransferFunction_sRGB, kCVAttachmentMode_ShouldPropagate);
  CVBufferSetAttachment(surface, kCVImageBufferYCbCrMatrixKey,
                        kCVImageBufferYCbCrMatrix_ITU_R_709_2, kCVAttachmentMode_ShouldPropagate);
}

static bool is_keyframe(CMSampleBufferRef sample) {
  NSArray *attachments = (__bridge NSArray *)CMSampleBufferGetSampleAttachmentsArray(sample, false);
  return ![attachments.firstObject[(id)kCMSampleAttachmentKey_NotSync] boolValue];
}

static OSStatus parameter_set(CMSampleBufferRef sample, size_t index, const uint8_t **bytes,
                              size_t *length, size_t *count) {
  int length_bytes = 0;
  OSStatus status = CMVideoFormatDescriptionGetH264ParameterSetAtIndex(
      CMSampleBufferGetFormatDescription(sample), index, bytes, length, count, &length_bytes);
  if (!status && length_bytes != unit_length_bytes)
    return kCMFormatDescriptionError_InvalidParameter;
  return status;
}

static OSStatus measure(CMSampleBufferRef sample, od_access_unit *unit) {
  unit->unit_bytes = CMBlockBufferGetDataLength(CMSampleBufferGetDataBuffer(sample));
  unit->keyframe = is_keyframe(sample);
  size_t count = unit->keyframe ? 1 : 0;
  for (size_t index = 0; index < count; index++) {
    const uint8_t *bytes = NULL;
    size_t length = 0;
    OSStatus status = parameter_set(sample, index, &bytes, &length, &count);
    if (status)
      return status;
    unit->parameter_bytes += sizeof(start_code) + length;
  }
  return noErr;
}

OSStatus od_encoder_encode(od_encoder *encoder, CVPixelBufferRef surface, bool force_keyframe,
                           od_access_unit *unit) {
  @autoreleasepool {
    *unit = (od_access_unit){0};
    replace_output(encoder, noErr, NULL);
    label_colors(surface);
    NSDictionary *options = force_keyframe
                                ? @{(id)kVTEncodeFrameOptionKey_ForceKeyFrame : @YES}
                                : nil;
    OSStatus status = VTCompressionSessionEncodeFrame(
        encoder->session, surface, CMClockGetTime(CMClockGetHostTimeClock()), kCMTimeInvalid,
        (__bridge CFDictionaryRef)options, NULL, NULL);
    if (!status)
      status = VTCompressionSessionCompleteFrames(encoder->session, kCMTimeInvalid);
    if (!status)
      status = encoder->output_status;
    if (status || !encoder->output || !CMSampleBufferGetDataBuffer(encoder->output))
      return status;
    return measure(encoder->output, unit);
  }
}

OSStatus od_encoder_copy(od_encoder *encoder, uint8_t *destination, od_access_unit unit) {
  @autoreleasepool {
    size_t count = unit.keyframe ? 1 : 0;
    for (size_t index = 0; index < count; index++) {
      const uint8_t *bytes = NULL;
      size_t length = 0;
      OSStatus status = parameter_set(encoder->output, index, &bytes, &length, &count);
      if (status)
        return status;
      memcpy(destination, start_code, sizeof(start_code));
      memcpy(destination + sizeof(start_code), bytes, length);
      destination += sizeof(start_code) + length;
    }
    return CMBlockBufferCopyDataBytes(CMSampleBufferGetDataBuffer(encoder->output), 0,
                                      unit.unit_bytes, destination);
  }
}

void od_encoder_destroy(od_encoder *encoder) {
  @autoreleasepool {
    if (encoder->session) {
      VTCompressionSessionInvalidate(encoder->session);
      CFRelease(encoder->session);
    }
    replace_output(encoder, noErr, NULL);
    free(encoder);
  }
}
