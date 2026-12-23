#include "power.h"

#import <CoreGraphics/CoreGraphics.h>

IOReturn od_power_declare_activity(IOPMAssertionID *activity) {
  return IOPMAssertionDeclareUserActivity(CFSTR("Dididesk viewer connected"), kIOPMUserActiveLocal,
                                          activity);
}

IOReturn od_power_keep_display_awake(IOPMAssertionID *assertion) {
  return IOPMAssertionCreateWithName(kIOPMAssertPreventUserIdleDisplaySleep, kIOPMAssertionLevelOn,
                                     CFSTR("Dididesk is sharing this screen"), assertion);
}

bool od_power_display_asleep(uint32_t display) {
  return CGDisplayIsAsleep(display);
}
