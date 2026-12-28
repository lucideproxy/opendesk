#import <AppKit/AppKit.h>
#include "menu.h"
#include "window.h"
#include "_cgo_export.h"

static const CGFloat windowWidth = 420;
static const CGFloat pictureHeight = 144;
static const CGFloat windowMargin = 16;
static const CGFloat cardMargin = 16;
static const CGFloat contentWidth = windowWidth - 2 * windowMargin;
static const CGFloat cardWidth = contentWidth - 2 * cardMargin;
static const CGFloat titlebarHeight = 28;
static const CGFloat screenMargin = 40;
static const CGFloat controlRadius = 8;
static const CGFloat boxPadding = 10;
static const NSTimeInterval permissionCheckInterval = 2;

static NSColor *rgb(uint32_t value) {
  return [NSColor colorWithSRGBRed:((value >> 16) & 255) / 255.0
                             green:((value >> 8) & 255) / 255.0
                              blue:(value & 255) / 255.0
                             alpha:1];
}

static NSColor *backgroundColor(void) {
  return rgb(0x08070c);
}
static NSColor *cardColor(void) {
  return rgb(0x121018);
}
static NSColor *borderColor(void) {
  return rgb(0x282436);
}
static NSColor *inputColor(void) {
  return rgb(0x1b1826);
}
static NSColor *inputBorderColor(void) {
  return rgb(0x35314a);
}
static NSColor *ringColor(void) {
  return rgb(0x7c5cff);
}
static NSColor *textColor(void) {
  return rgb(0xf5f3fb);
}
static NSColor *mutedColor(void) {
  return rgb(0xb0abc0);
}
static NSColor *primaryColor(void) {
  return rgb(0x5f3bf5);
}
static NSColor *dangerColor(void) {
  return rgb(0xff7280);
}

static NSColor *toneColor(NSString *tone) {
  if ([tone isEqual:@"good"]) {
    return rgb(0x63dfa0);
  }
  return [tone isEqual:@"warn"] ? rgb(0xf3bd55) : rgb(0x8a859b);
}

static NSBezierPath *rounded(NSRect rect, CGFloat radius) {
  return [NSBezierPath bezierPathWithRoundedRect:rect xRadius:radius yRadius:radius];
}

static void drawBox(NSRect bounds, NSColor *fill, NSColor *border) {
  [fill setFill];
  [rounded(bounds, controlRadius) fill];
  [border setStroke];
  [rounded(NSInsetRect(bounds, 0.5, 0.5), controlRadius - 0.5) stroke];
}

@interface ODPicture : NSView
@property(nonatomic) NSImage *image;
@end

@implementation ODPicture
- (void)drawRect:(NSRect)dirtyRect {
  NSGraphicsContext.currentContext.imageInterpolation = NSImageInterpolationNone;
  [self.image drawInRect:self.bounds];
}

- (BOOL)mouseDownCanMoveWindow {
  return YES;
}
@end

@interface ODMonitor : NSView
@end

@implementation ODMonitor
- (NSSize)intrinsicContentSize {
  return NSMakeSize(20, 20);
}

- (BOOL)isFlipped {
  return YES;
}

- (void)drawRect:(NSRect)dirtyRect {
  NSAffineTransform *grid = [NSAffineTransform transform];
  [grid scaleBy:self.bounds.size.width / 24];
  [grid concat];
  NSBezierPath *lines = rounded(NSMakeRect(2, 3, 20, 14), 2);
  [lines moveToPoint:NSMakePoint(8, 21)];
  [lines lineToPoint:NSMakePoint(16, 21)];
  [lines moveToPoint:NSMakePoint(12, 17)];
  [lines lineToPoint:NSMakePoint(12, 21)];
  lines.lineWidth = 2;
  lines.lineCapStyle = NSLineCapStyleRound;
  [mutedColor() setStroke];
  [lines stroke];
}
@end

@interface ODDot : NSView
@property(nonatomic) NSColor *color;
@end

@implementation ODDot
- (NSSize)intrinsicContentSize {
  return NSMakeSize(7, 7);
}

- (void)drawRect:(NSRect)dirtyRect {
  [self.color setFill];
  [[NSBezierPath bezierPathWithOvalInRect:self.bounds] fill];
}
@end

@interface ODButton : NSButton
@property(nonatomic) NSDictionary *described;
@property(nonatomic) CGFloat height;
@property(nonatomic) BOOL hovered;
@end

@implementation ODButton
- (NSDictionary *)titleAttributes {
  NSString *style = self.described[@"style"];
  NSColor *color = [style isEqual:@"danger"] ? dangerColor() : textColor();
  return @{
    NSFontAttributeName : [NSFont systemFontOfSize:13 weight:NSFontWeightMedium],
    NSForegroundColorAttributeName : color,
  };
}

- (NSSize)intrinsicContentSize {
  CGFloat text = [self.title sizeWithAttributes:self.titleAttributes].width;
  return NSMakeSize(ceil(text) + 24, self.height);
}

- (void)setTitle:(NSString *)title {
  [super setTitle:title];
  [self invalidateIntrinsicContentSize];
  self.needsDisplay = YES;
}

- (void)drawSurface {
  NSString *style = self.described[@"style"];
  BOOL raised = self.enabled && (self.hovered || self.highlighted);
  if ([style isEqual:@"primary"]) {
    [[primaryColor() colorWithAlphaComponent:raised ? 0.8 : 1] setFill];
    [rounded(self.bounds, controlRadius) fill];
  } else if ([style isEqual:@"danger"]) {
    [[dangerColor() colorWithAlphaComponent:raised ? 0.3 : 0.2] setFill];
    [rounded(self.bounds, controlRadius) fill];
  } else {
    drawBox(self.bounds, raised ? borderColor() : inputColor(), inputBorderColor());
  }
}

- (void)drawRect:(NSRect)dirtyRect {
  CGContextRef context = NSGraphicsContext.currentContext.CGContext;
  CGContextSetAlpha(context, self.enabled ? 1 : 0.5);
  CGContextBeginTransparencyLayer(context, NULL);
  [self drawSurface];
  NSSize size = [self.title sizeWithAttributes:self.titleAttributes];
  NSPoint origin = NSMakePoint(round((self.bounds.size.width - size.width) / 2),
                               round((self.bounds.size.height - size.height) / 2));
  [self.title drawAtPoint:origin withAttributes:self.titleAttributes];
  CGContextEndTransparencyLayer(context);
}

- (NSRect)focusRingMaskBounds {
  return self.bounds;
}

- (void)drawFocusRingMask {
  [rounded(self.bounds, controlRadius) fill];
}

- (void)updateTrackingAreas {
  [super updateTrackingAreas];
  for (NSTrackingArea *area in self.trackingAreas.copy) {
    if (area.owner == self) {
      [self removeTrackingArea:area];
    }
  }
  NSTrackingAreaOptions options =
      NSTrackingMouseEnteredAndExited | NSTrackingActiveInKeyWindow | NSTrackingInVisibleRect;
  [self addTrackingArea:[[NSTrackingArea alloc] initWithRect:NSZeroRect
                                                     options:options
                                                       owner:self
                                                    userInfo:nil]];
}

- (void)mouseEntered:(NSEvent *)event {
  self.hovered = YES;
  self.needsDisplay = YES;
}

- (void)mouseExited:(NSEvent *)event {
  self.hovered = NO;
  self.needsDisplay = YES;
}

- (BOOL)mouseDownCanMoveWindow {
  return NO;
}
@end

@interface ODSwitch : NSButton
@property(nonatomic) NSDictionary *described;
@property(nonatomic) BOOL on;
@end

@implementation ODSwitch
- (NSSize)intrinsicContentSize {
  return NSMakeSize(32, 18);
}

- (void)drawRect:(NSRect)dirtyRect {
  BOOL on = self.state == NSControlStateValueOn;
  [(on ? primaryColor() : inputBorderColor()) setFill];
  [rounded(self.bounds, self.bounds.size.height / 2) fill];
  [textColor() setFill];
  [[NSBezierPath bezierPathWithOvalInRect:NSMakeRect(on ? 16 : 2, 2, 14, 14)] fill];
}

- (NSRect)focusRingMaskBounds {
  return self.bounds;
}

- (void)drawFocusRingMask {
  [rounded(self.bounds, self.bounds.size.height / 2) fill];
}

- (BOOL)mouseDownCanMoveWindow {
  return NO;
}
@end

static NSDictionary *describedBy(NSResponder *control) {
  if ([control isKindOfClass:ODButton.class]) {
    return ((ODButton *)control).described;
  }
  return [control isKindOfClass:ODSwitch.class] ? ((ODSwitch *)control).described : nil;
}

static void collectControls(NSView *view, NSNumber *command, NSMutableArray<NSView *> *found) {
  if ([describedBy(view)[@"command"] isEqual:command]) {
    [found addObject:view];
  }
  for (NSView *child in view.subviews) {
    collectControls(child, command, found);
  }
}

@interface ODBox : NSView
@property(nonatomic) NSTextField *text;
@end

@implementation ODBox
- (instancetype)initWithText:(NSTextField *)text height:(CGFloat)height {
  if ((self = [super init])) {
    _text = text;
    text.translatesAutoresizingMaskIntoConstraints = NO;
    [self addSubview:text];
    [NSLayoutConstraint activateConstraints:@[
      [self.widthAnchor constraintEqualToConstant:cardWidth],
      [self.heightAnchor constraintEqualToConstant:height],
      [text.leadingAnchor constraintEqualToAnchor:self.leadingAnchor constant:boxPadding],
      [text.trailingAnchor constraintEqualToAnchor:self.trailingAnchor constant:-boxPadding],
      [text.centerYAnchor constraintEqualToAnchor:self.centerYAnchor],
    ]];
  }
  return self;
}

- (void)drawRect:(NSRect)dirtyRect {
  BOOL typing = self.text.editable && self.text.currentEditor != nil;
  drawBox(self.bounds, inputColor(), typing ? ringColor() : inputBorderColor());
}
@end

@interface ODField : NSTextField
@end

@implementation ODField
- (BOOL)becomeFirstResponder {
  self.superview.needsDisplay = YES;
  return [super becomeFirstResponder];
}

- (void)textDidEndEditing:(NSNotification *)notification {
  [super textDidEndEditing:notification];
  self.superview.needsDisplay = YES;
}
@end

@interface ODColumn : NSStackView
@end

@implementation ODColumn
- (BOOL)isFlipped {
  return YES;
}
@end

static NSStackView *column(CGFloat spacing) {
  ODColumn *stack = [[ODColumn alloc] init];
  stack.orientation = NSUserInterfaceLayoutOrientationVertical;
  stack.alignment = NSLayoutAttributeLeading;
  stack.spacing = spacing;
  return stack;
}

static void fixWidth(NSView *view, CGFloat width) {
  [view.widthAnchor constraintEqualToConstant:width].active = YES;
}

static NSTextField *label(NSString *text, NSFont *font, NSColor *color, CGFloat width) {
  NSTextField *made = [NSTextField wrappingLabelWithString:text];
  made.font = font;
  made.textColor = color;
  made.selectable = NO;
  made.preferredMaxLayoutWidth = width;
  fixWidth(made, width);
  return made;
}

@interface ODWindow : NSObject <NSWindowDelegate>
@property(nonatomic, readonly) NSWindow *window;
@property(nonatomic, readonly) NSStackView *content;
@property(nonatomic, readonly) NSTextField *field;
@property(nonatomic, readonly) ODBox *fieldBox;
@property(nonatomic, readonly) uintptr_t handle;
@property(nonatomic, readonly) BOOL main;
@property(nonatomic) BOOL fieldShown;
@property(nonatomic) BOOL placed;
@property(nonatomic) NSTimer *timer;
@end

@implementation ODWindow
- (instancetype)initWithHandle:(uintptr_t)handle title:(NSString *)title main:(BOOL)main {
  if ((self = [super init])) {
    [NSApplication sharedApplication];
    _handle = handle;
    _main = main;
    NSWindowStyleMask style = NSWindowStyleMaskTitled | NSWindowStyleMaskClosable |
                              NSWindowStyleMaskMiniaturizable |
                              NSWindowStyleMaskFullSizeContentView;
    _window = [[NSWindow alloc] initWithContentRect:NSMakeRect(0, 0, windowWidth, windowWidth)
                                          styleMask:style
                                            backing:NSBackingStoreBuffered
                                              defer:YES];
    _window.releasedWhenClosed = NO;
    _window.title = title;
    _window.titlebarAppearsTransparent = YES;
    _window.titleVisibility = main ? NSWindowTitleHidden : NSWindowTitleVisible;
    _window.movableByWindowBackground = YES;
    _window.appearance = [NSAppearance appearanceNamed:NSAppearanceNameDarkAqua];
    _window.backgroundColor = backgroundColor();
    _window.delegate = self;

    _content = column(12);
    NSScrollView *scroll = [[NSScrollView alloc] init];
    scroll.drawsBackground = NO;
    scroll.hasVerticalScroller = YES;
    scroll.autohidesScrollers = YES;
    scroll.automaticallyAdjustsContentInsets = NO;
    scroll.documentView = _content;
    _content.translatesAutoresizingMaskIntoConstraints = NO;
    [NSLayoutConstraint activateConstraints:@[
      [_content.topAnchor constraintEqualToAnchor:scroll.contentView.topAnchor],
      [_content.leadingAnchor constraintEqualToAnchor:scroll.contentView.leadingAnchor],
      [_content.widthAnchor constraintEqualToConstant:windowWidth],
    ]];
    _window.contentView = scroll;

    _field = [ODField textFieldWithString:@""];
    _field.usesSingleLineMode = YES;
    _field.cell.scrollable = YES;
    _field.bezeled = NO;
    _field.drawsBackground = NO;
    _field.focusRingType = NSFocusRingTypeNone;
    _field.font = [NSFont systemFontOfSize:13];
    _field.textColor = textColor();
    _fieldBox = [[ODBox alloc] initWithText:_field height:32];
  }
  return self;
}

- (void)choose:(ODButton *)sender {
  NSDictionary *button = sender.described;
  NSString *payload = button[@"payload"];
  if ([button[@"submits"] boolValue]) {
    payload = self.field.stringValue;
  }
  trayItemChosen(self.handle, [button[@"command"] intValue], (char *)payload.UTF8String);
  if ([button[@"feedback"] length]) {
    sender.title = button[@"feedback"];
  }
}

- (void)toggle:(ODSwitch *)sender {
  sender.state = sender.on ? NSControlStateValueOn : NSControlStateValueOff;
  NSString *payload = sender.described[@"payload"];
  trayItemChosen(self.handle, [sender.described[@"command"] intValue], (char *)payload.UTF8String);
}

- (NSButton *)buttonFrom:(NSDictionary *)described height:(CGFloat)height {
  ODButton *button = [ODButton buttonWithTitle:described[@"title"]
                                        target:self
                                        action:@selector(choose:)];
  button.bordered = NO;
  button.described = described;
  button.height = height;
  button.enabled = ![described[@"disabled"] boolValue];
  button.hasDestructiveAction = [described[@"style"] isEqual:@"danger"];
  if ([described[@"style"] isEqual:@"primary"]) {
    button.keyEquivalent = @"\r";
  }
  return button;
}

- (NSView *)buttonsFrom:(NSArray<NSDictionary *> *)described {
  NSStackView *row = [[NSStackView alloc] init];
  row.spacing = 8;
  row.distribution = NSStackViewDistributionFillEqually;
  for (NSDictionary *button in described) {
    [row addArrangedSubview:[self buttonFrom:button height:32]];
  }
  fixWidth(row, cardWidth);
  return row;
}

- (NSView *)rowWithText:(NSView *)text control:(NSView *)control {
  NSStackView *row = [[NSStackView alloc] init];
  row.alignment = NSLayoutAttributeCenterY;
  [row addView:text inGravity:NSStackViewGravityLeading];
  if (control) {
    [row addView:control inGravity:NSStackViewGravityTrailing];
  }
  fixWidth(row, cardWidth);
  return row;
}

- (NSView *)headerFrom:(NSDictionary *)page {
  NSDictionary *action = [page[@"actions"] firstObject];
  NSView *control = action ? [self buttonFrom:action height:28] : nil;
  ODMonitor *monitor = [[ODMonitor alloc] init];
  CGFloat room = cardWidth - monitor.intrinsicContentSize.width - 12;
  if (control) {
    room -= control.fittingSize.width + 16;
  }
  ODDot *dot = [[ODDot alloc] init];
  dot.color = toneColor(page[@"tone"]);
  NSStackView *status = [NSStackView stackViewWithViews:@[
    dot, label(page[@"status"], [NSFont systemFontOfSize:12], mutedColor(), room - 15)
  ]];
  status.spacing = 8;
  NSStackView *text = column(3);
  [text addArrangedSubview:label(page[@"title"],
                                 [NSFont systemFontOfSize:14 weight:NSFontWeightMedium],
                                 textColor(), room)];
  [text addArrangedSubview:status];
  NSStackView *machine = [NSStackView stackViewWithViews:@[ monitor, text ]];
  machine.spacing = 12;
  return [self cardOf:@[ [self rowWithText:machine control:control] ]];
}

- (NSView *)controlFrom:(NSDictionary *)block {
  NSDictionary *button = [block[@"buttons"] firstObject];
  if (!button) {
    return nil;
  }
  if ([block[@"kind"] isEqual:@"row"]) {
    return [self buttonFrom:button height:28];
  }
  ODSwitch *control = [[ODSwitch alloc] init];
  [control setButtonType:NSButtonTypeSwitch];
  control.title = @"";
  control.described = button;
  control.on = [block[@"on"] boolValue];
  control.state = control.on ? NSControlStateValueOn : NSControlStateValueOff;
  control.target = self;
  control.action = @selector(toggle:);
  control.cell.accessibilityLabel = block[@"text"];
  control.cell.accessibilitySubrole = NSAccessibilitySwitchSubrole;
  return control;
}

- (NSView *)settingFrom:(NSDictionary *)block {
  NSView *control = [self controlFrom:block];
  CGFloat room = control ? cardWidth - control.fittingSize.width - 16 : cardWidth;
  NSStackView *text = column(2);
  [text addArrangedSubview:label(block[@"text"],
                                 [NSFont systemFontOfSize:13 weight:NSFontWeightMedium],
                                 textColor(), room)];
  if ([block[@"detail"] length]) {
    [text addArrangedSubview:label(block[@"detail"], [NSFont systemFontOfSize:12], mutedColor(),
                                   room)];
  }
  return [self rowWithText:text control:control];
}

- (NSView *)codeFrom:(NSString *)code {
  CGFloat size = code.length > 24 ? 15 : 18;
  NSTextField *shown =
      label(code, [NSFont monospacedSystemFontOfSize:size weight:NSFontWeightMedium], textColor(),
            cardWidth - 2 * boxPadding);
  shown.selectable = YES;
  shown.alignment = NSTextAlignmentCenter;
  return [[ODBox alloc] initWithText:shown height:44];
}

- (NSView *)fieldFrom:(NSDictionary *)block {
  if (!self.fieldShown) {
    self.field.stringValue = block[@"text"];
  }
  self.field.placeholderString = block[@"detail"];
  return self.fieldBox;
}

- (NSView *)viewFrom:(NSDictionary *)block {
  NSString *kind = block[@"kind"];
  NSString *text = block[@"text"];
  if ([self isSetting:kind]) {
    return [self settingFrom:block];
  }
  if ([kind isEqual:@"code"]) {
    return [self codeFrom:text];
  }
  if ([kind isEqual:@"field"]) {
    return [self fieldFrom:block];
  }
  if ([kind isEqual:@"buttons"]) {
    return [self buttonsFrom:block[@"buttons"]];
  }
  if ([kind isEqual:@"heading"]) {
    return label(text, [NSFont systemFontOfSize:14 weight:NSFontWeightMedium], textColor(),
                 cardWidth);
  }
  NSColor *color = [kind isEqual:@"problem"] ? dangerColor() : mutedColor();
  return label(text, [NSFont systemFontOfSize:13], color, cardWidth);
}

- (NSView *)divider {
  NSBox *line = [[NSBox alloc] init];
  line.boxType = NSBoxCustom;
  line.borderWidth = 0;
  line.fillColor = borderColor();
  [line.heightAnchor constraintEqualToConstant:1].active = YES;
  fixWidth(line, cardWidth);
  return line;
}

- (NSStackView *)cardOf:(NSArray<NSView *> *)views {
  NSStackView *card = column(12);
  card.edgeInsets = NSEdgeInsetsMake(cardMargin, cardMargin, cardMargin, cardMargin);
  for (NSView *view in views) {
    [card addArrangedSubview:view];
  }
  card.wantsLayer = YES;
  card.layer.backgroundColor = cardColor().CGColor;
  card.layer.borderColor = borderColor().CGColor;
  card.layer.borderWidth = 1;
  card.layer.cornerRadius = 14;
  fixWidth(card, contentWidth);
  return card;
}

- (BOOL)isSetting:(NSString *)kind {
  return [@[ @"row", @"switch" ] containsObject:kind ?: @""];
}

- (NSView *)cardFrom:(NSArray<NSDictionary *> *)blocks {
  NSStackView *card = [self cardOf:@[]];
  NSString *before = nil;
  NSView *above = nil;
  for (NSDictionary *block in blocks) {
    NSString *kind = block[@"kind"];
    NSView *view = [self viewFrom:block];
    if ([self isSetting:before] && [self isSetting:kind]) {
      [card addArrangedSubview:[self divider]];
    }
    [card addArrangedSubview:view];
    if ([before isEqual:@"heading"] && [kind isEqual:@"text"]) {
      [card setCustomSpacing:4 afterView:above];
    }
    before = kind;
    above = view;
  }
  return card;
}

- (void)addPicture:(NSString *)name {
  ODPicture *picture = [[ODPicture alloc] init];
  picture.image = [NSBundle.mainBundle imageForResource:name];
  fixWidth(picture, windowWidth);
  [picture.heightAnchor constraintEqualToConstant:pictureHeight].active = YES;
  [self.content addArrangedSubview:picture];
}

- (NSArray<NSView *> *)controlsLike:(NSDictionary *)described {
  NSMutableArray<NSView *> *found = [NSMutableArray array];
  if (described) {
    collectControls(self.content, described[@"command"], found);
  }
  return found;
}

- (void)focusControlLike:(NSDictionary *)described at:(NSUInteger)index {
  NSArray<NSView *> *controls = [self controlsLike:described];
  NSView *next = controls.count > 0 ? controls[MIN(index, controls.count - 1)] : nil;
  for (NSView *control in controls) {
    if ([describedBy(control)[@"payload"] isEqual:described[@"payload"]]) {
      next = control;
      break;
    }
  }
  if (next.acceptsFirstResponder) {
    [self.window makeFirstResponder:next];
  }
}

- (void)fill:(NSDictionary *)page {
  BOOL typing = self.fieldShown && self.field.currentEditor != nil;
  NSRange selected = self.field.currentEditor.selectedRange;
  NSResponder *focused = self.window.firstResponder;
  NSDictionary *described = describedBy(focused);
  NSUInteger index = [[self controlsLike:described] indexOfObjectIdenticalTo:(NSView *)focused];
  for (NSView *view in self.content.arrangedSubviews.copy) {
    [view removeFromSuperview];
  }
  BOOL hasField = NO;
  NSMutableArray<NSView *> *parts = [NSMutableArray array];
  BOOL pictured = [page[@"picture"] length] > 0;
  if (pictured) {
    [self addPicture:page[@"picture"]];
    [parts addObject:[self headerFrom:page]];
  }
  for (NSArray<NSDictionary *> *card in page[@"cards"]) {
    for (NSDictionary *block in card) {
      hasField = hasField || [block[@"kind"] isEqual:@"field"];
    }
    [parts addObject:[self cardFrom:card]];
  }
  NSStackView *body = column(12);
  body.edgeInsets =
      NSEdgeInsetsMake(pictured ? 4 : titlebarHeight + 8, windowMargin, windowMargin, windowMargin);
  for (NSView *part in parts) {
    [body addArrangedSubview:part];
  }
  [self.content addArrangedSubview:body];
  BOOL appeared = hasField && !self.fieldShown;
  self.fieldShown = hasField;
  [self fit];
  [self.window recalculateKeyViewLoop];
  if (hasField && (typing || appeared)) {
    [self.window makeFirstResponder:self.field];
    if (typing) {
      self.field.currentEditor.selectedRange = selected;
    }
  } else {
    [self focusControlLike:described at:index];
  }
}

- (void)fit {
  [self.content layoutSubtreeIfNeeded];
  NSScreen *screen = self.window.screen ?: NSScreen.mainScreen;
  CGFloat most = screen ? screen.visibleFrame.size.height - screenMargin : CGFLOAT_MAX;
  CGFloat height = MIN(self.content.fittingSize.height, most);
  NSRect frame = [self.window frameRectForContentRect:NSMakeRect(0, 0, windowWidth, height)];
  frame.origin.x = self.window.frame.origin.x;
  frame.origin.y = NSMaxY(self.window.frame) - frame.size.height;
  [self.window setFrame:frame display:YES];
}

- (void)show:(BOOL)takeFocus {
  if (!self.placed) {
    self.placed = YES;
    [self.window center];
  }
  if (self.main && !self.timer) {
    uintptr_t handle = self.handle;
    self.timer = [NSTimer scheduledTimerWithTimeInterval:permissionCheckInterval
                                                 repeats:YES
                                                   block:^(NSTimer *timer) {
                                                     trayRender(handle);
                                                   }];
  }
  if (!takeFocus) {
    [self.window orderFront:nil];
    return;
  }
  trayActivate();
  [self.window makeKeyAndOrderFront:nil];
}

- (void)stop {
  [self.timer invalidate];
  self.timer = nil;
}

- (void)windowWillClose:(NSNotification *)notification {
  [self stop];
}
@end

static ODWindow *windowFrom(void *window) {
  return (__bridge ODWindow *)window;
}

void *trayWindowCreate(uintptr_t handle, const char *title, bool main) {
  @autoreleasepool {
    return (__bridge_retained void *)[[ODWindow alloc] initWithHandle:handle
                                                                title:@(title)
                                                                 main:main];
  }
}

void trayWindowFill(void *window, const char *page) {
  @autoreleasepool {
    NSData *encoded = [NSData dataWithBytes:page length:strlen(page)];
    NSDictionary *decoded = [NSJSONSerialization JSONObjectWithData:encoded options:0 error:nil];
    [windowFrom(window) fill:decoded];
  }
}

void trayWindowShow(void *window, bool takeFocus) {
  @autoreleasepool {
    [windowFrom(window) show:takeFocus];
  }
}

void trayWindowRelease(void *window) {
  @autoreleasepool {
    ODWindow *released = (__bridge_transfer ODWindow *)window;
    [released stop];
    [released.window close];
  }
}

bool trayHasPicture(const char *name) {
  @autoreleasepool {
    return [NSBundle.mainBundle imageForResource:@(name)] != nil;
  }
}

static void describeView(NSView *view, NSMutableArray<NSString *> *lines) {
  if ([view isKindOfClass:ODSwitch.class]) {
    ODSwitch *control = (ODSwitch *)view;
    [lines addObject:[NSString stringWithFormat:@"switch %@ %@", control.cell.accessibilityLabel,
                                                control.state ? @"on" : @"off"]];
  } else if ([view isKindOfClass:NSButton.class]) {
    NSButton *button = (NSButton *)view;
    [lines addObject:[NSString stringWithFormat:@"button %@%@%@", button.title,
                                                button.keyEquivalent.length ? @" [return]" : @"",
                                                button.enabled ? @"" : @" disabled"]];
  } else if ([view isKindOfClass:NSTextField.class]) {
    NSTextField *field = (NSTextField *)view;
    [lines addObject:[NSString stringWithFormat:@"%@ %@", field.editable ? @"field" : @"label",
                                                field.stringValue]];
  } else {
    for (NSView *child in view.subviews) {
      describeView(child, lines);
    }
  }
}

char *trayWindowDescribe(void *window) {
  @autoreleasepool {
    NSMutableArray<NSString *> *lines = [NSMutableArray array];
    describeView(windowFrom(window).content, lines);
    return strdup([lines componentsJoinedByString:@"\n"].UTF8String);
  }
}

void trayWindowType(void *window, const char *text) {
  @autoreleasepool {
    NSTextView *editor = (NSTextView *)windowFrom(window).field.currentEditor;
    [editor insertText:@(text) replacementRange:editor.selectedRange];
  }
}

static NSControl *controlTitled(NSView *view, NSString *title) {
  if ([view isKindOfClass:NSButton.class] && [((NSButton *)view).title isEqual:title]) {
    return (NSControl *)view;
  }
  if ([view isKindOfClass:ODSwitch.class] &&
      [((ODSwitch *)view).cell.accessibilityLabel isEqual:title]) {
    return (NSControl *)view;
  }
  for (NSView *child in view.subviews) {
    NSControl *found = controlTitled(child, title);
    if (found) {
      return found;
    }
  }
  return nil;
}

void trayWindowFocus(void *window, const char *control) {
  @autoreleasepool {
    ODWindow *focused = windowFrom(window);
    [focused.window makeFirstResponder:controlTitled(focused.content, @(control))];
  }
}

char *trayWindowFocused(void *window) {
  @autoreleasepool {
    NSDictionary *described = describedBy(windowFrom(window).window.firstResponder);
    NSString *focused =
        [NSString stringWithFormat:@"%@ %@", described[@"title"], described[@"payload"]];
    return strdup(focused.UTF8String);
  }
}

void trayWindowClick(void *window, const char *button) {
  @autoreleasepool {
    [controlTitled(windowFrom(window).content, @(button)) performClick:nil];
  }
}
