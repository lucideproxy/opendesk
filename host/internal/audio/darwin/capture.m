#include "capture.h"

#import <CoreGraphics/CoreGraphics.h>
#import <ScreenCaptureKit/ScreenCaptureKit.h>

#include "_cgo_export.h"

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

@interface ODSoundCapture : NSObject <SCStreamOutput, SCStreamDelegate>
@end

@implementation ODSoundCapture {
  SCStream *_stream;
  dispatch_queue_t _queue;
  uintptr_t _receiver;
  BOOL _running;
}

- (instancetype)initWithReceiver:(uintptr_t)receiver {
  self = [super init];
  _receiver = receiver;
  _queue = dispatch_queue_create(
      "opendesk.sound", dispatch_queue_attr_make_with_qos_class(DISPATCH_QUEUE_SERIAL,
                                                                QOS_CLASS_USER_INTERACTIVE, 0));
  return self;
}

- (void)start {
  [SCShareableContent
      getShareableContentWithCompletionHandler:^(SCShareableContent *content, NSError *failure) {
        dispatch_async(self->_queue, ^{
          [self listenTo:content.displays.firstObject failure:failure];
        });
      }];
}

- (void)listenTo:(SCDisplay *)display failure:(NSError *)failure {
  if (!_receiver)
    return;
  if (failure || !display) {
    [self endWith:failure ? failed_with(failure) : failed(@"no display is on")];
    return;
  }
  SCContentFilter *filter = [[SCContentFilter alloc] initWithDisplay:display excludingWindows:@[]];
  _stream = [[SCStream alloc] initWithFilter:filter configuration:sound_only() delegate:self];
  for (NSNumber *type in @[ @(SCStreamOutputTypeAudio), @(SCStreamOutputTypeScreen) ]) {
    NSError *rejected = nil;
    if (![_stream addStreamOutput:self
                             type:type.integerValue
               sampleHandlerQueue:_queue
                            error:&rejected]) {
      [self endWith:failed_with(rejected)];
      return;
    }
  }
  [_stream startCaptureWithCompletionHandler:^(NSError *refusal) {
    dispatch_async(self->_queue, ^{
      [self startedWith:refusal];
    });
  }];
}

- (void)startedWith:(NSError *)failure {
  if (failure) {
    [self endWith:failed_with(failure)];
    return;
  }
  if (!_receiver) {
    [_stream stopCaptureWithCompletionHandler:nil];
    return;
  }
  _running = YES;
  odSoundStarted(_receiver);
}

- (void)endWith:(od_sound_result)result {
  if (_receiver)
    odSoundStopped(_receiver, &result);
}

- (void)stop {
  __block SCStream *running = nil;
  dispatch_sync(_queue, ^{
    self->_receiver = 0;
    running = self->_running ? self->_stream : nil;
  });
  if (!running)
    return;
  dispatch_semaphore_t stopped = dispatch_semaphore_create(0);
  [running stopCaptureWithCompletionHandler:^(NSError *failure) {
    dispatch_semaphore_signal(stopped);
  }];
  if (dispatch_semaphore_wait(stopped, dispatch_time(DISPATCH_TIME_NOW, stop_timeout)) != 0)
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
    [self endWith:failed_with(error)];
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

void *od_sound_create(uintptr_t receiver) {
  @autoreleasepool {
    return (void *)CFBridgingRetain([[ODSoundCapture alloc] initWithReceiver:receiver]);
  }
}

void od_sound_start(void *capture) {
  @autoreleasepool {
    [(__bridge ODSoundCapture *)capture start];
  }
}

void od_sound_stop(void *capture) {
  @autoreleasepool {
    [(ODSoundCapture *)CFBridgingRelease(capture) stop];
  }
}
