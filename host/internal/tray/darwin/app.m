#import <AppKit/AppKit.h>
#include "app.h"
#include "_cgo_export.h"

@interface ODApp : NSObject <NSApplicationDelegate>
@property(nonatomic) uintptr_t handle;
@property(nonatomic) int showHome;
@property(nonatomic) int showSettings;
@end

static ODApp *app;

static BOOL launchedByLoginItem(void) {
  NSAppleEventDescriptor *event = NSAppleEventManager.sharedAppleEventManager.currentAppleEvent;
  return event.eventID == kAEOpenApplication &&
         [event paramDescriptorForKeyword:keyAEPropData].enumCodeValue == keyAELaunchedAsLogInItem;
}

@implementation ODApp
- (void)applicationDidFinishLaunching:(NSNotification *)notification {
  trayLaunched(self.handle, launchedByLoginItem());
}

- (void)applicationDidBecomeActive:(NSNotification *)notification {
  trayBecameActive(self.handle);
}

- (BOOL)applicationShouldHandleReopen:(NSApplication *)sender hasVisibleWindows:(BOOL)visible {
  [self openHome];
  return NO;
}

- (NSApplicationTerminateReply)applicationShouldTerminate:(NSApplication *)sender {
  trayTerminating(self.handle);
  return NSTerminateNow;
}

- (BOOL)applicationSupportsSecureRestorableState:(NSApplication *)sender {
  return YES;
}

- (void)openHome {
  trayItemChosen(self.handle, self.showHome, "");
}

- (void)openSettings {
  trayItemChosen(self.handle, self.showSettings, "");
}
@end

static NSMenuItem *add(NSMenu *menu, NSString *title, SEL action, NSString *key) {
  return [menu addItemWithTitle:title action:action keyEquivalent:key];
}

static NSMenu *attach(NSMenu *bar, NSString *title) {
  NSMenuItem *holder = [[NSMenuItem alloc] init];
  holder.submenu = [[NSMenu alloc] initWithTitle:title];
  [bar addItem:holder];
  return holder.submenu;
}

static NSMenu *newMenuBar(void) {
  NSMenu *bar = [[NSMenu alloc] init];

  NSMenu *main = attach(bar, @"OpenDesk");
  add(main, @"About OpenDesk", @selector(orderFrontStandardAboutPanel:), @"");
  [main addItem:NSMenuItem.separatorItem];
  add(main, @"Settings…", @selector(openSettings), @",").target = app;
  [main addItem:NSMenuItem.separatorItem];
  add(main, @"Hide OpenDesk", @selector(hide:), @"h");
  add(main, @"Hide Others", @selector(hideOtherApplications:), @"h").keyEquivalentModifierMask =
      NSEventModifierFlagCommand | NSEventModifierFlagOption;
  add(main, @"Show All", @selector(unhideAllApplications:), @"");
  [main addItem:NSMenuItem.separatorItem];
  add(main, @"Quit OpenDesk", @selector(terminate:), @"q");

  NSMenu *edit = attach(bar, @"Edit");
  add(edit, @"Undo", NSSelectorFromString(@"undo:"), @"z");
  add(edit, @"Redo", NSSelectorFromString(@"redo:"), @"Z");
  [edit addItem:NSMenuItem.separatorItem];
  add(edit, @"Cut", @selector(cut:), @"x");
  add(edit, @"Copy", @selector(copy:), @"c");
  add(edit, @"Paste", @selector(paste:), @"v");
  add(edit, @"Select All", @selector(selectAll:), @"a");

  NSMenu *window = attach(bar, @"Window");
  add(window, @"Close", @selector(performClose:), @"w");
  add(window, @"Minimize", @selector(performMiniaturize:), @"m");
  [window addItem:NSMenuItem.separatorItem];
  add(window, @"OpenDesk", @selector(openHome), @"0").target = app;
  return bar;
}

void trayBecomeApp(uintptr_t handle, int showHome, int showSettings) {
  @autoreleasepool {
    [NSApplication sharedApplication];
    app = [[ODApp alloc] init];
    app.handle = handle;
    app.showHome = showHome;
    app.showSettings = showSettings;
    NSApp.mainMenu = newMenuBar();
    NSApp.delegate = app;
    [NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
  }
}

char *trayDescribeMenus(void) {
  @autoreleasepool {
    NSMutableArray<NSString *> *lines = [NSMutableArray array];
    for (NSMenuItem *holder in newMenuBar().itemArray) {
      for (NSMenuItem *item in holder.submenu.itemArray) {
        if (!item.separatorItem) {
          [lines addObject:[NSString stringWithFormat:@"%@ > %@ [%@] %@", holder.submenu.title,
                                                      item.title, item.keyEquivalent,
                                                      NSStringFromSelector(item.action)]];
        }
      }
    }
    return strdup([lines componentsJoinedByString:@"\n"].UTF8String);
  }
}
