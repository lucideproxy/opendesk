#ifndef DIDIDESK_FAILURE_H
#define DIDIDESK_FAILURE_H

#include "capture.h"

#import <Foundation/Foundation.h>

od_failure od_failure_from_error(NSError *error);
od_failure od_failure_with_message(const char *message);
od_failure od_failure_no_display(void);

#endif
