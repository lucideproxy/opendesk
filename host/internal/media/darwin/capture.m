#include "capture.h"
#include "configuration.h"
#include "failure.h"

#import <ScreenCaptureKit/ScreenCaptureKit.h>
#import <stdatomic.h>

#include "_cgo_export.h"

static const int64_t start_timeout = 5 * NSEC_PER_SEC;
static const int64_t stop_timeout = 2 * NSEC_PER_SEC;
static const int64_t update_timeout = 2 * NSEC_PER_SEC;

static od_geometry read_geometry(NSDictionary *info) {
  CGRect content = CGRectZero;
  NSDictionary *rectangle = info[SCStreamFrameInfoContentRect];
  if (rectangle)
    CGRectMakeWithDictionaryRepresentation((__bridge CFDictionaryRef)rectangle, &content);
  return (od_geometry){
      .width = content.size.width,
      .height = content.size.height,
      .content_scale = [info[SCStreamFrameInfoContentScale] doubleValue],
      .display_scale = [info[SCStreamFrameInfoScaleFactor] doubleValue],
  };
}

static int64_t nanoseconds_since(NSNumber *display_time) {
  if (!display_time)
    return 0;
  CMTime displayed = CMClockMakeHostTimeFromSystemUnits(display_time.unsignedLongLongValue);
  CMTime age = CMTimeSubtract(CMClockGetTime(CMClockGetHostTimeClock()), displayed);
  return MAX(0, (int64_t)(CMTimeGetSeconds(age) * NSEC_PER_SEC));
}

@interface ODCapture : NSObject <SCStreamOutput, SCStreamDelegate>
@end

@implementation ODCapture {
  SCStream *_stream;
  dispatch_queue_t _queue;
  uintptr_t _receiver;
  atomic_bool _abandoned;
  dispatch_semaphore_t _stopped;
}

- (instancetype)initWithDisplay:(od_display)display
                       settings:(od_capture_settings)settings
                       receiver:(uintptr_t)receiver {
  self = [super init];
  _receiver = receiver;
  _stopped = dispatch_semaphore_create(0);
  _queue = dispatch_queue_create(
      "dididesk.capture", dispatch_queue_attr_make_with_qos_class(DISPATCH_QUEUE_SERIAL,
                                                                  QOS_CLASS_USER_INTERACTIVE, 0));
  _stream = [[SCStream alloc] initWithFilter:(__bridge SCContentFilter *)display.filter
                               configuration:od_configuration_make(settings)
                                    delegate:self];
  return self;
}

- (od_failure)start {
  NSError *rejected = nil;
  if (![_stream addStreamOutput:self
                           type:SCStreamOutputTypeScreen
             sampleHandlerQueue:_queue
                          error:&rejected])
    return od_failure_from_error(rejected);
  dispatch_semaphore_t answered = dispatch_semaphore_create(0);
  __block NSError *error = nil;
  [_stream startCaptureWithCompletionHandler:^(NSError *failure) {
    error = failure;
    dispatch_semaphore_signal(answered);
    if (!failure && atomic_load(&self->_abandoned))
      [self->_stream stopCaptureWithCompletionHandler:nil];
  }];
  if (dispatch_semaphore_wait(answered, dispatch_time(DISPATCH_TIME_NOW, start_timeout)))
    return od_failure_with_message("starting screen capture timed out");
  return error ? od_failure_from_error(error) : (od_failure){0};
}

- (void)detach {
  dispatch_sync(_queue, ^{
    self->_receiver = 0;
  });
  atomic_store(&_abandoned, true);
  dispatch_semaphore_t stopped = _stopped;
  [_stream stopCaptureWithCompletionHandler:^(NSError *failure) {
    dispatch_semaphore_signal(stopped);
  }];
}

- (void)awaitStop {
  if (dispatch_semaphore_wait(_stopped, dispatch_time(DISPATCH_TIME_NOW, stop_timeout)))
    NSLog(@"Dididesk: screen capture did not confirm that it stopped");
}

- (od_failure)reconfigure:(od_capture_settings)settings {
  dispatch_semaphore_t answered = dispatch_semaphore_create(0);
  __block NSError *error = nil;
  [_stream updateConfiguration:od_configuration_make(settings)
             completionHandler:^(NSError *failure) {
               error = failure;
               dispatch_semaphore_signal(answered);
             }];
  if (dispatch_semaphore_wait(answered, dispatch_time(DISPATCH_TIME_NOW, update_timeout)))
    return od_failure_with_message("changing the capture settings timed out");
  return error ? od_failure_from_error(error) : (od_failure){0};
}

- (void)stream:(SCStream *)stream
    didOutputSampleBuffer:(CMSampleBufferRef)sample
                   ofType:(SCStreamOutputType)type {
  if (!_receiver || type != SCStreamOutputTypeScreen)
    return;
  NSArray *attachments = (__bridge NSArray *)CMSampleBufferGetSampleAttachmentsArray(sample, false);
  NSDictionary *info = attachments.firstObject;
  SCFrameStatus status = [info[SCStreamFrameInfoStatus] integerValue];
  CVPixelBufferRef surface = CMSampleBufferGetImageBuffer(sample);
  if (!surface || (status != SCFrameStatusComplete && status != SCFrameStatusStarted))
    return;
  odPictureCaptured(_receiver, CVPixelBufferRetain(surface),
                    nanoseconds_since(info[SCStreamFrameInfoDisplayTime]), read_geometry(info));
}

- (void)stream:(SCStream *)stream didStopWithError:(NSError *)error {
  dispatch_async(_queue, ^{
    if (!self->_receiver)
      return;
    od_failure failure = od_failure_from_error(error);
    odCaptureStopped(self->_receiver, &failure);
  });
}

@end

od_failure od_capture_start(od_display display, od_capture_settings settings, uintptr_t receiver,
                            void **started) {
  @autoreleasepool {
    ODCapture *capture = [[ODCapture alloc] initWithDisplay:display
                                                   settings:settings
                                                   receiver:receiver];
    od_failure failure = [capture start];
    if (failure.kind == OD_FAILURE_NONE) {
      *started = (void *)CFBridgingRetain(capture);
    } else {
      [capture detach];
    }
    return failure;
  }
}

od_failure od_capture_reconfigure(void *capture, od_capture_settings settings) {
  @autoreleasepool {
    return [(__bridge ODCapture *)capture reconfigure:settings];
  }
}

void od_capture_detach(void *capture) {
  @autoreleasepool {
    [(__bridge ODCapture *)capture detach];
  }
}

void od_capture_await_stop(void *capture) {
  @autoreleasepool {
    [(__bridge ODCapture *)capture awaitStop];
  }
}

void od_capture_release(void *capture) {
  @autoreleasepool {
    CFBridgingRelease(capture);
  }
}
