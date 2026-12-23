#import <AppKit/AppKit.h>
#include "menu.h"
#include "_cgo_export.h"

@interface ODMenuView : NSObject <NSMenuDelegate>
@property(nonatomic, readonly) NSMenu *menu;
@property(nonatomic) NSStatusItem *statusItem;
@property(nonatomic) NSImage *image;
@property(nonatomic, copy) NSString *title;
@property(nonatomic) BOOL dimmed;
@property(nonatomic, readonly) uintptr_t handle;
@end

static __weak ODMenuView *latestView;

@implementation ODMenuView
- (instancetype)initWithHandle:(uintptr_t)handle {
  if ((self = [super init])) {
    _handle = handle;
    _menu = [[NSMenu alloc] initWithTitle:@"Dididesk"];
    _menu.autoenablesItems = NO;
    _menu.delegate = self;
  }
  return self;
}

- (void)menuNeedsUpdate:(NSMenu *)menu {
  trayRender(self.handle);
}

- (void)choose:(NSMenuItem *)item {
  trayItemChosen(self.handle, (int)item.tag, "");
}

- (void)applyIcon {
  NSStatusBarButton *button = self.statusItem.button;
  button.image = self.image;
  NSString *fallback = self.image ? @"" : @"Dididesk";
  button.title = self.title.length ? self.title : fallback;
  button.imagePosition = button.title.length ? NSImageLeading : NSImageOnly;
  button.appearsDisabled = self.dimmed;
}
@end

static ODMenuView *viewFrom(void *view) {
  return (__bridge ODMenuView *)view;
}

void *trayViewCreate(uintptr_t handle) {
  @autoreleasepool {
    [NSApplication sharedApplication];
    ODMenuView *view = [[ODMenuView alloc] initWithHandle:handle];
    latestView = view;
    return (__bridge_retained void *)view;
  }
}

void trayViewRelease(void *view) {
  @autoreleasepool {
    ODMenuView *released = (__bridge_transfer ODMenuView *)view;
    if (released.statusItem) {
      [NSStatusBar.systemStatusBar removeStatusItem:released.statusItem];
    }
  }
}

void trayViewShowStatusItem(void *view) {
  @autoreleasepool {
    ODMenuView *shown = viewFrom(view);
    shown.statusItem =
        [NSStatusBar.systemStatusBar statusItemWithLength:NSVariableStatusItemLength];
    shown.statusItem.menu = shown.menu;
    [shown applyIcon];
  }
}

static NSMenu *menuFrom(void *menu) {
  return (__bridge NSMenu *)menu;
}

void *trayViewMenu(void *view) {
  return (__bridge void *)viewFrom(view).menu;
}

void trayViewClear(void *view) {
  @autoreleasepool {
    [viewFrom(view).menu removeAllItems];
  }
}

void trayMenuAddItem(void *view, const char *title, int command) {
  @autoreleasepool {
    ODMenuView *target = viewFrom(view);
    NSMenuItem *item = [[NSMenuItem alloc] initWithTitle:@(title) action:NULL keyEquivalent:@""];
    item.tag = command;
    item.enabled = command != 0;
    if (command != 0) {
      item.target = target;
      item.action = @selector(choose:);
    }
    [target.menu addItem:item];
  }
}

void trayMenuAddSeparator(void *menu) {
  @autoreleasepool {
    [menuFrom(menu) addItem:NSMenuItem.separatorItem];
  }
}

bool trayViewSetIcon(void *view, const char *asset, const char *symbol, const char *title,
                     const char *description, bool dimmed) {
  @autoreleasepool {
    ODMenuView *target = viewFrom(view);
    NSImage *image = asset[0] ? [NSBundle.mainBundle imageForResource:@(asset)] : nil;
    image.accessibilityDescription = @(description);
    if (!image) {
      image = [NSImage imageWithSystemSymbolName:@(symbol) accessibilityDescription:@(description)];
    }
    image.template = YES;
    target.image = image;
    target.title = @(title);
    target.dimmed = dimmed;
    [target applyIcon];
    return image != nil;
  }
}

void trayViewOpenMenu(void *view) {
  @autoreleasepool {
    NSMenu *menu = viewFrom(view).menu;
    [menu.delegate menuNeedsUpdate:menu];
  }
}

int trayViewIconWidth(void *view) {
  return (int)viewFrom(view).image.size.width;
}

int trayViewIconScales(void *view) {
  return (int)viewFrom(view).image.representations.count;
}

int trayMenuItemCount(void *menu) {
  return (int)menuFrom(menu).numberOfItems;
}

char *trayMenuItemTitle(void *menu, int index) {
  @autoreleasepool {
    return strdup([menuFrom(menu) itemAtIndex:index].title.UTF8String);
  }
}

void trayMenuChooseItem(void *menu, int index) {
  @autoreleasepool {
    [menuFrom(menu) performActionForItemAtIndex:index];
  }
}

char *trayBundleIdentifier(void) {
  @autoreleasepool {
    return strdup((NSBundle.mainBundle.bundleIdentifier ?: @"").UTF8String);
  }
}

bool trayScreenRecordingGranted(void) {
  return CGPreflightScreenCaptureAccess();
}

bool trayAccessibilityGranted(void) {
  return AXIsProcessTrusted();
}

void trayRequestScreenRecording(void) {
  CGRequestScreenCaptureAccess();
}

void trayRequestAccessibility(void) {
  @autoreleasepool {
    NSDictionary *options = @{(__bridge NSString *)kAXTrustedCheckOptionPrompt : @YES};
    AXIsProcessTrustedWithOptions((__bridge CFDictionaryRef)options);
  }
}

static NSAlert *newConfirmation(const char *question, const char *detail, const char *action) {
  NSAlert *alert = [[NSAlert alloc] init];
  alert.messageText = @(question);
  alert.informativeText = @(detail);
  NSButton *proceed = [alert addButtonWithTitle:@(action)];
  proceed.hasDestructiveAction = YES;
  proceed.keyEquivalent = @"";
  [alert addButtonWithTitle:@"Cancel"].keyEquivalent = @"\033";
  return alert;
}

void trayActivate(void) {
  if (@available(macOS 14.0, *)) {
    [NSApp activate];
  } else {
    [NSApp activateIgnoringOtherApps:YES];
  }
}

bool trayConfirm(const char *question, const char *detail, const char *action) {
  @autoreleasepool {
    if (NSApp.modalWindow) {
      return false;
    }
    NSAlert *alert = newConfirmation(question, detail, action);
    trayActivate();
    return [alert runModal] == NSAlertFirstButtonReturn;
  }
}

char *trayDescribeConfirmation(const char *question, const char *detail, const char *action) {
  @autoreleasepool {
    [NSApplication sharedApplication];
    NSAlert *alert = newConfirmation(question, detail, action);
    [alert layout];
    NSMutableArray<NSString *> *lines =
        [NSMutableArray arrayWithObjects:alert.messageText, alert.informativeText, nil];
    for (NSButton *button in alert.buttons) {
      NSString *key = [button.keyEquivalent isEqual:@"\r"]     ? @"return"
                      : [button.keyEquivalent isEqual:@"\033"] ? @"escape"
                                                               : button.keyEquivalent;
      [lines addObject:[NSString stringWithFormat:@"%@ [%@]", button.title, key]];
    }
    return strdup([lines componentsJoinedByString:@"\n"].UTF8String);
  }
}

bool trayOnMainThread(void) {
  return NSThread.isMainThread;
}

void trayRunLoop(void) {
  @autoreleasepool {
    [NSApplication sharedApplication];
    [NSApp run];
  }
}

static void wakeEventLoop(void) {
  [NSApp postEvent:[NSEvent otherEventWithType:NSEventTypeApplicationDefined
                                      location:NSZeroPoint
                                 modifierFlags:0
                                     timestamp:0
                                  windowNumber:0
                                       context:nil
                                       subtype:0
                                         data1:0
                                         data2:0]
           atStart:YES];
}

void trayStopRunLoop(void) {
  dispatch_async(dispatch_get_main_queue(), ^{
    if (!NSApp.running) {
      trayStopRunLoop();
      return;
    }
    if (NSApp.modalWindow) {
      [NSApp stopModalWithCode:NSModalResponseAbort];
      wakeEventLoop();
      trayStopRunLoop();
      return;
    }
    [latestView.menu cancelTracking];
    [NSApp stop:nil];
    wakeEventLoop();
  });
}

void trayRenderOnMainThread(uintptr_t handle) {
  dispatch_async(dispatch_get_main_queue(), ^{
    trayRender(handle);
  });
}

static NSPasteboard *pasteboardNamed(const char *name) {
  return name[0] ? [NSPasteboard pasteboardWithName:@(name)] : NSPasteboard.generalPasteboard;
}

void trayCopyText(const char *pasteboard, const char *text) {
  @autoreleasepool {
    NSPasteboard *board = pasteboardNamed(pasteboard);
    [board prepareForNewContentsWithOptions:NSPasteboardContentsCurrentHostOnly];
    [board setString:@(text) forType:NSPasteboardTypeString];
    [board setString:@"" forType:@"org.nspasteboard.ConcealedType"];
  }
}

char *trayTakeText(const char *pasteboard) {
  @autoreleasepool {
    NSPasteboard *board = pasteboardNamed(pasteboard);
    NSString *text = [board stringForType:NSPasteboardTypeString];
    BOOL concealed = [board.types containsObject:@"org.nspasteboard.ConcealedType"];
    NSString *taken = [NSString stringWithFormat:@"%@%@", concealed ? @"concealed:" : @"", text];
    char *copy = strdup(taken.UTF8String);
    [board releaseGlobally];
    return copy;
  }
}

void trayOpenURL(const char *url) {
  @autoreleasepool {
    [NSWorkspace.sharedWorkspace openURL:[NSURL URLWithString:@(url)]];
  }
}
