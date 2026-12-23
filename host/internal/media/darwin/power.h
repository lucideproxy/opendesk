#ifndef DIDIDESK_POWER_H
#define DIDIDESK_POWER_H

#include <IOKit/pwr_mgt/IOPMLib.h>
#include <stdbool.h>

IOReturn od_power_declare_activity(IOPMAssertionID *activity);
IOReturn od_power_keep_display_awake(IOPMAssertionID *assertion);
bool od_power_display_asleep(uint32_t display);

#endif
