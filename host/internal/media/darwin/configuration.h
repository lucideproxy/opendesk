#ifndef DIDIDESK_CONFIGURATION_H
#define DIDIDESK_CONFIGURATION_H

#include "capture.h"

#import <ScreenCaptureKit/ScreenCaptureKit.h>

SCStreamConfiguration *od_configuration_make(od_capture_settings settings);

#endif
