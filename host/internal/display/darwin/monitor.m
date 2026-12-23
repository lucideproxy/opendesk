#include "monitor.h"

#import <Foundation/Foundation.h>

static const CGFloat fast_refresh_rate = 120;
static const CGFloat usual_refresh_rate = 60;
static const CGFloat side_in_millimeters = 600;

@protocol ODVirtualMode
- (instancetype)initWithWidth:(NSUInteger)width
                       height:(NSUInteger)height
                  refreshRate:(CGFloat)refreshRate;
@end

@protocol ODVirtualSettings
@property(nonatomic) unsigned int hiDPI;
@property(retain, nonatomic) NSArray *modes;
@end

@protocol ODVirtualDescriptor
@property(nonatomic) unsigned int vendorID;
@property(nonatomic) unsigned int productID;
@property(nonatomic) unsigned int serialNum;
@property(nonatomic) unsigned int maxPixelsWide;
@property(nonatomic) unsigned int maxPixelsHigh;
@property(nonatomic) CGSize sizeInMillimeters;
@property(retain, nonatomic) NSString *name;
@property(retain, nonatomic) dispatch_queue_t queue;
@end

@protocol ODVirtualDisplay
@property(readonly, nonatomic) CGDirectDisplayID displayID;
- (instancetype)initWithDescriptor:(id)descriptor;
- (BOOL)applySettings:(id)settings;
@end

static Class mode_class(void) {
  return NSClassFromString(@"CGVirtualDisplayMode");
}

static Class settings_class(void) {
  return NSClassFromString(@"CGVirtualDisplaySettings");
}

static Class descriptor_class(void) {
  return NSClassFromString(@"CGVirtualDisplayDescriptor");
}

static Class display_class(void) {
  return NSClassFromString(@"CGVirtualDisplay");
}

static bool answers(Class type, NSArray<NSString *> *selectors) {
  for (NSString *selector in selectors) {
    if (![type instancesRespondToSelector:NSSelectorFromString(selector)])
      return false;
  }
  return true;
}

bool od_monitor_supported(void) {
  @autoreleasepool {
    return answers(mode_class(), @[ @"initWithWidth:height:refreshRate:" ]) &&
           answers(settings_class(), @[ @"setHiDPI:", @"setModes:" ]) &&
           answers(descriptor_class(),
                   @[
                     @"setVendorID:", @"setProductID:", @"setSerialNum:", @"setMaxPixelsWide:",
                     @"setMaxPixelsHigh:", @"setSizeInMillimeters:", @"setName:", @"setQueue:"
                   ]) &&
           answers(display_class(), @[ @"initWithDescriptor:", @"applySettings:", @"displayID" ]);
  }
}

void *od_monitor_create(od_monitor_identity identity) {
  @autoreleasepool {
    @try {
      id<ODVirtualDescriptor> descriptor = [descriptor_class() new];
      descriptor.name = @(identity.name);
      descriptor.vendorID = identity.vendor;
      descriptor.productID = identity.product;
      descriptor.serialNum = identity.serial;
      descriptor.maxPixelsWide = identity.longest_side_pixels;
      descriptor.maxPixelsHigh = identity.longest_side_pixels;
      descriptor.sizeInMillimeters = CGSizeMake(side_in_millimeters, side_in_millimeters);
      descriptor.queue = dispatch_get_global_queue(QOS_CLASS_USER_INITIATED, 0);
      id display = [(id<ODVirtualDisplay>)[display_class() alloc] initWithDescriptor:descriptor];
      return (void *)CFBridgingRetain(display);
    } @catch (NSException *exception) {
      NSLog(@"OpenDesk: macOS refused a virtual monitor: %@", exception);
      return NULL;
    }
  }
}

uint32_t od_monitor_display(void *monitor) {
  return ((__bridge id<ODVirtualDisplay>)monitor).displayID;
}

static bool apply_mode(void *monitor, int width, int height, CGFloat refresh_rate) {
  @autoreleasepool {
    @try {
      id<ODVirtualSettings> settings = [settings_class() new];
      settings.hiDPI = 1;
      settings.modes = @[ [(id<ODVirtualMode>)[mode_class() alloc] initWithWidth:width
                                                                          height:height
                                                                     refreshRate:refresh_rate] ];
      return [(__bridge id<ODVirtualDisplay>)monitor applySettings:settings];
    } @catch (NSException *exception) {
      NSLog(@"OpenDesk: macOS refused a size for the virtual monitor: %@", exception);
      return false;
    }
  }
}

bool od_monitor_apply(void *monitor, int width, int height) {
  return apply_mode(monitor, width, height, fast_refresh_rate) ||
         apply_mode(monitor, width, height, usual_refresh_rate);
}

void od_monitor_release(void *monitor) {
  @autoreleasepool {
    CFBridgingRelease(monitor);
  }
}
