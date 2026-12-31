#include "samples.h"

#import <CoreAudio/CoreAudioTypes.h>

static AudioStreamBasicDescription describe(od_test_format format) {
  UInt32 bytes = format.is_integer ? sizeof(int16_t) : sizeof(float);
  UInt32 kind = format.is_integer ? kAudioFormatFlagIsSignedInteger : kAudioFormatFlagIsFloat;
  UInt32 channels_together = format.is_planar ? 1 : (UInt32)format.channels;
  return (AudioStreamBasicDescription){
      .mSampleRate = format.sample_rate,
      .mFormatID = kAudioFormatLinearPCM,
      .mFormatFlags = kind | kAudioFormatFlagIsPacked |
                      (format.is_planar ? kAudioFormatFlagIsNonInterleaved : 0),
      .mBytesPerPacket = bytes * channels_together,
      .mFramesPerPacket = 1,
      .mBytesPerFrame = bytes * channels_together,
      .mChannelsPerFrame = (UInt32)format.channels,
      .mBitsPerChannel = bytes * 8,
  };
}

CMSampleBufferRef od_test_sample(od_test_format format, const void *data, size_t size,
                                 int moments) {
  AudioStreamBasicDescription description = describe(format);
  CMFormatDescriptionRef kind = NULL;
  CMBlockBufferRef block = NULL;
  CMSampleBufferRef sample = NULL;
  CMAudioFormatDescriptionCreate(kCFAllocatorDefault, &description, 0, NULL, 0, NULL, NULL, &kind);
  CMBlockBufferCreateWithMemoryBlock(kCFAllocatorDefault, NULL, size, kCFAllocatorDefault, NULL, 0,
                                     size, kCMBlockBufferAssureMemoryNowFlag, &block);
  if (kind && block && CMBlockBufferReplaceDataBytes(data, block, 0, size) == noErr)
    CMAudioSampleBufferCreateReadyWithPacketDescriptions(kCFAllocatorDefault, block, kind, moments,
                                                         kCMTimeZero, NULL, &sample);
  if (kind)
    CFRelease(kind);
  if (block)
    CFRelease(block);
  return sample;
}
