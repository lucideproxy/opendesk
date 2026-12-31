#include "capture.h"

#import <CoreGraphics/CoreGraphics.h>
#import <ScreenCaptureKit/ScreenCaptureKit.h>
#import <stdatomic.h>

#include "_cgo_export.h"

static const int64_t lookup_timeout = 3 * NSEC_PER_SEC;
static const int64_t start_timeout = 5 * NSEC_PER_SEC;
static const int64_t stop_timeout = 2 * NSEC_PER_SEC;
static const int smallest_picture = 2;

static od_sound_result failed(NSString *reason) {
  od_sound_result result = {.outcome = OD_SOUND_FAILED};
  strlcpy(result.message, reason.UTF8String, sizeof(result.message));
  return result;
}

static od_sound_result failed_with(NSError *error) {
  od_sound_result result = failed([NSString
      stringWithFormat:@"%@ (%@ %ld)", error.localizedDescription, error.domain, (long)error.code]);
  if (![error.domain isEqualToString:SCStreamErrorDomain])
    return result;
  if (error.code == SCStreamErrorUserDeclined)
    result.outcome = OD_SOUND_NOT_PERMITTED;
  if (error.code == SCStreamErrorUserStopped)
    result.outcome = OD_SOUND_STOPPED_BY_USER;
  return result;
}

static BOOL timed_out(dispatch_semaphore_t answered, int64_t limit) {
  return dispatch_semaphore_wait(answered, dispatch_time(DISPATCH_TIME_NOW, limit)) != 0;
}

static SCStreamConfiguration *sound_only(void) {
  SCStreamConfiguration *configuration = [SCStreamConfiguration new];
  configuration.capturesAudio = YES;
  configuration.sampleRate = 48000;
  configuration.channelCount = 2;
  configuration.excludesCurrentProcessAudio = YES;
  if (@available(macOS 15.0, *))
    configuration.captureMicrophone = NO;
  configuration.width = smallest_picture;
  configuration.height = smallest_picture;
  configuration.minimumFrameInterval = CMTimeMake(1, 1);
  configuration.showsCursor = NO;
  return configuration;
}

static od_sound_result find_any_display(SCContentFilter **filter) {
  dispatch_semaphore_t answered = dispatch_semaphore_create(0);
  __block SCShareableContent *content = nil;
  __block NSError *error = nil;
  [SCShareableContent
      getShareableContentWithCompletionHandler:^(SCShareableContent *received, NSError *failure) {
        content = received;
        error = failure;
        dispatch_semaphore_signal(answered);
      }];
  if (timed_out(answered, lookup_timeout))
    return failed(@"listing displays timed out");
  if (error)
    return failed_with(error);
  SCDisplay *display = content.displays.firstObject;
  if (!display)
    return failed(@"no display is on");
  *filter = [[SCContentFilter alloc] initWithDisplay:display excludingWindows:@[]];
  return (od_sound_result){0};
}

@interface ODSoundCapture : NSObject <SCStreamOutput, SCStreamDelegate>
@end

@implementation ODSoundCapture {
  SCStream *_stream;
  dispatch_queue_t _queue;
  uintptr_t _receiver;
  atomic_bool _abandoned;
}

- (instancetype)initWithFilter:(SCContentFilter *)filter receiver:(uintptr_t)receiver {
  self = [super init];
  _receiver = receiver;
  _queue = dispatch_queue_create(
      "opendesk.sound", dispatch_queue_attr_make_with_qos_class(DISPATCH_QUEUE_SERIAL,
                                                                QOS_CLASS_USER_INTERACTIVE, 0));
  _stream = [[SCStream alloc] initWithFilter:filter configuration:sound_only() delegate:self];
  return self;
}

- (od_sound_result)start {
  for (NSNumber *type in @[ @(SCStreamOutputTypeAudio), @(SCStreamOutputTypeScreen) ]) {
    NSError *rejected = nil;
    if (![_stream addStreamOutput:self
                             type:type.integerValue
               sampleHandlerQueue:_queue
                            error:&rejected])
      return failed_with(rejected);
  }
  dispatch_semaphore_t answered = dispatch_semaphore_create(0);
  __block NSError *error = nil;
  [_stream startCaptureWithCompletionHandler:^(NSError *failure) {
    error = failure;
    dispatch_semaphore_signal(answered);
    if (!failure && atomic_load(&self->_abandoned))
      [self->_stream stopCaptureWithCompletionHandler:nil];
  }];
  if (timed_out(answered, start_timeout))
    return failed(@"starting to listen timed out");
  return error ? failed_with(error) : (od_sound_result){0};
}

- (void)stop {
  dispatch_sync(_queue, ^{
    self->_receiver = 0;
  });
  atomic_store(&_abandoned, true);
  dispatch_semaphore_t stopped = dispatch_semaphore_create(0);
  [_stream stopCaptureWithCompletionHandler:^(NSError *failure) {
    dispatch_semaphore_signal(stopped);
  }];
  if (timed_out(stopped, stop_timeout))
    NSLog(@"OpenDesk: sound capture did not confirm that it stopped");
}

- (void)stream:(SCStream *)stream
    didOutputSampleBuffer:(CMSampleBufferRef)sample
                   ofType:(SCStreamOutputType)type {
  if (_receiver && type == SCStreamOutputTypeAudio)
    od_sound_deliver(sample, _receiver);
}

- (void)stream:(SCStream *)stream didStopWithError:(NSError *)error {
  dispatch_async(_queue, ^{
    if (!self->_receiver)
      return;
    od_sound_result result = failed_with(error);
    odSoundStopped(self->_receiver, &result);
  });
}

@end

bool od_sound_permitted(void) {
  return CGPreflightScreenCaptureAccess();
}

od_sound_settings od_sound_settings_used(void) {
  @autoreleasepool {
    SCStreamConfiguration *configuration = sound_only();
    od_sound_settings settings = {
        .captures_audio = configuration.capturesAudio,
        .leaves_out_this_app = configuration.excludesCurrentProcessAudio,
        .sample_rate = (int)configuration.sampleRate,
        .channels = (int)configuration.channelCount,
        .width = (int)configuration.width,
        .height = (int)configuration.height,
    };
    if (@available(macOS 15.0, *))
      settings.captures_microphone = configuration.captureMicrophone;
    return settings;
  }
}

od_sound_result od_sound_start(uintptr_t receiver, void **started) {
  @autoreleasepool {
    SCContentFilter *filter = nil;
    od_sound_result result = find_any_display(&filter);
    if (result.outcome != OD_SOUND_OK)
      return result;
    ODSoundCapture *capture = [[ODSoundCapture alloc] initWithFilter:filter receiver:receiver];
    result = [capture start];
    if (result.outcome == OD_SOUND_OK)
      *started = (void *)CFBridgingRetain(capture);
    else
      [capture stop];
    return result;
  }
}

void od_sound_stop(void *capture) {
  @autoreleasepool {
    [(ODSoundCapture *)CFBridgingRelease(capture) stop];
  }
}
