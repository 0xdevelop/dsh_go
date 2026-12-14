#import <Cocoa/Cocoa.h>
#import <objc/runtime.h>

extern void dgDarwinTrayAction(int action);
extern void dgDarwinRequestShow(void);

@class DGTrayTarget;

static NSStatusItem *dgStatusItem;
static NSMenu *dgStatusMenu;
static DGTrayTarget *dgTrayTarget;
static NSMenuItem *dgToggleItem;

void dg_request_show(void);

@interface DGTrayTarget : NSObject
- (void)dgHandle:(id)sender;
@end

@implementation DGTrayTarget
- (void)dgHandle:(id)sender {
  dgDarwinTrayAction((int)[sender tag]);
}
@end

static BOOL dgReopen(id self, SEL cmd, NSApplication *app, BOOL hasVisible) {
  (void)self;
  (void)cmd;
  (void)app;
  (void)hasVisible;
  dg_request_show();
  return YES;
}

void dg_request_show(void) {
  dgDarwinRequestShow();
}

void dg_install_reopen(void) {
  id delegate = [NSApp delegate];
  if (delegate == nil) return;
  Class cls = [delegate class];
  SEL sel = @selector(applicationShouldHandleReopen:hasVisibleWindows:);
  Method method = class_getInstanceMethod(cls, sel);
  if (method != NULL && method_getImplementation(method) == (IMP)dgReopen) return;
  if (method != NULL) {
    method_setImplementation(method, (IMP)dgReopen);
    return;
  }
  class_addMethod(cls, sel, (IMP)dgReopen, "B@:@B");
}

int dg_order_front(const char *title) {
  if (title == NULL) return 0;
  @autoreleasepool {
    NSString *wanted = [NSString stringWithUTF8String:title];
    for (NSWindow *window in [NSApp windows]) {
      if (!window.isVisible) continue;
      if (window.title != nil && [window.title isEqualToString:wanted]) {
        [window orderFrontRegardless];
        [window makeKeyAndOrderFront:nil];
        return 1;
      }
    }
  }
  return 0;
}

int dg_tray_start(const char *tooltip, const unsigned char *iconBytes, int iconLength) {
  @autoreleasepool {
    [NSApplication sharedApplication];
    [NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
    dgTrayTarget = [[DGTrayTarget alloc] init];
    dgStatusItem = [[[NSStatusBar systemStatusBar] statusItemWithLength:NSSquareStatusItemLength] retain];
    if (dgStatusItem == nil || dgStatusItem.button == nil) return 0;

    NSImage *image = nil;
    if (iconBytes != NULL && iconLength > 0) {
      NSData *data = [NSData dataWithBytes:iconBytes length:(NSUInteger)iconLength];
      image = [[NSImage alloc] initWithData:data];
    }
    if (image != nil) {
      image.size = NSMakeSize(18, 18);
      image.template = NO;
      dgStatusItem.button.image = image;
    } else {
      dgStatusItem.button.title = @"DSH";
    }
    if (tooltip != NULL) dgStatusItem.button.toolTip = [NSString stringWithUTF8String:tooltip];

    dgStatusMenu = [[NSMenu alloc] init];
    NSMenuItem *openItem = [[NSMenuItem alloc] initWithTitle:@"Open Harness Manager" action:@selector(dgHandle:) keyEquivalent:@""];
    openItem.tag = 1; openItem.target = dgTrayTarget; [dgStatusMenu addItem:openItem];
    dgToggleItem = [[NSMenuItem alloc] initWithTitle:@"Start Service" action:@selector(dgHandle:) keyEquivalent:@""];
    dgToggleItem.tag = 2; dgToggleItem.target = dgTrayTarget; [dgStatusMenu addItem:dgToggleItem];
    NSMenuItem *logsItem = [[NSMenuItem alloc] initWithTitle:@"Open Logs" action:@selector(dgHandle:) keyEquivalent:@""];
    logsItem.tag = 3; logsItem.target = dgTrayTarget; [dgStatusMenu addItem:logsItem];
    [dgStatusMenu addItem:[NSMenuItem separatorItem]];
    NSMenuItem *quitItem = [[NSMenuItem alloc] initWithTitle:@"Quit" action:@selector(dgHandle:) keyEquivalent:@"q"];
    quitItem.tag = 4; quitItem.target = dgTrayTarget; [dgStatusMenu addItem:quitItem];
    dgStatusItem.menu = dgStatusMenu;
    dg_install_reopen();
    return 1;
  }
}

void dg_tray_set_running(int running) {
  @autoreleasepool {
    if (dgToggleItem != nil) dgToggleItem.title = running ? @"Stop Service" : @"Start Service";
    if (dgStatusItem.button != nil) dgStatusItem.button.toolTip = running ? @"DeepSeek Harness is running" : @"DeepSeek Harness is stopped";
  }
}

void dg_tray_stop(void) {
  @autoreleasepool {
    if (dgStatusItem != nil) [[NSStatusBar systemStatusBar] removeStatusItem:dgStatusItem];
    [dgStatusItem release];
    [dgStatusMenu release];
    dgToggleItem = nil;
    dgStatusItem = nil;
    dgStatusMenu = nil;
    dgTrayTarget = nil;
  }
}
