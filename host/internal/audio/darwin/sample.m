#include "capture.h"

#import <CoreAudio/CoreAudioTypes.h>

#include "_cgo_export.h"

static const UInt32 most_buffers = 2;

typedef struct {
  AudioBufferList list;
  AudioBuffer second;
} two_buffers;

static bool is_readable(CMSampleBufferRef sample) {
  CMFormatDescriptionRef description = CMSampleBufferGetFormatDescription(sample);
  const AudioStreamBasicDescription *format =
      description ? CMAudioFormatDescriptionGetStreamBasicDescription(description) : NULL;
  return format && format->mFormatID == kAudioFormatLinearPCM &&
         (format->mFormatFlags & kAudioFormatFlagIsFloat) &&
         !(format->mFormatFlags & kAudioFormatFlagIsBigEndian) && format->mBitsPerChannel == 32 &&
         format->mSampleRate == 48000;
}

static CMBlockBufferRef open_buffers(CMSampleBufferRef sample, two_buffers *buffers) {
  size_t needed = 0;
  CMBlockBufferRef owner = NULL;
  OSStatus status = CMSampleBufferGetAudioBufferListWithRetainedBlockBuffer(sample, &needed, NULL,
                                                                            0, NULL, NULL, 0, NULL);
  if (status != noErr || needed > sizeof(*buffers))
    return NULL;
  status = CMSampleBufferGetAudioBufferListWithRetainedBlockBuffer(
      sample, NULL, &buffers->list, needed, NULL, NULL,
      kCMSampleBufferFlag_AudioBufferList_Assure16ByteAlignment, &owner);
  return status == noErr ? owner : NULL;
}

void od_sound_deliver(CMSampleBufferRef sample, uintptr_t receiver) {
  two_buffers buffers = {0};
  CMBlockBufferRef owner = is_readable(sample) ? open_buffers(sample, &buffers) : NULL;
  if (!owner) {
    odSoundUnreadable(receiver);
    return;
  }
  const AudioBuffer *first = &buffers.list.mBuffers[0];
  UInt32 stride = first->mNumberChannels;
  size_t moments = stride ? first->mDataByteSize / sizeof(float) / stride : 0;
  float *left = first->mData;
  float *right = stride > 1 ? left + 1 : left;
  if (buffers.list.mNumberBuffers == most_buffers)
    right = buffers.second.mData;
  if (left && right && moments > 0)
    odSoundCaptured(receiver, left, right, (int)stride, (int)moments);
  CFRelease(owner);
}
