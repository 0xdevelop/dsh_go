#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>

static NSWindow *dgHarnessWindow;
static WKWebView *dgHarnessWeb;

void dg_install_reopen(void);

void dg_app_activate(void) {
  @autoreleasepool {
    [NSApplication sharedApplication];
    [NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
    [NSApp activateIgnoringOtherApps:YES];
    dg_install_reopen();
  }
}

int dg_harness_view_open(const char *urlText, int x, int y, int w, int h) {
  @autoreleasepool {
    if (urlText == NULL) return 0;
    NSURL *url = [NSURL URLWithString:[NSString stringWithUTF8String:urlText]];
    if (url == nil) return 0;
    NSScreen *screen = [NSScreen mainScreen];
    if (screen == nil) return 0;
    CGFloat top = NSMaxY(screen.frame);
    NSRect frame = NSMakeRect(x, top - y - h, w, h);
    if (dgHarnessWindow == nil) {
      dgHarnessWindow = [[NSWindow alloc] initWithContentRect:frame
                                                    styleMask:(NSWindowStyleMaskTitled | NSWindowStyleMaskClosable | NSWindowStyleMaskMiniaturizable | NSWindowStyleMaskResizable)
                                                      backing:NSBackingStoreBuffered
                                                        defer:NO];
      dgHarnessWindow.title = @"DeepSeek Harness";
      dgHarnessWindow.releasedWhenClosed = NO;
      WKWebViewConfiguration *configuration = [[WKWebViewConfiguration alloc] init];
      dgHarnessWeb = [[WKWebView alloc] initWithFrame:dgHarnessWindow.contentView.bounds configuration:configuration];
      dgHarnessWeb.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
      [dgHarnessWindow.contentView addSubview:dgHarnessWeb];
    } else {
      [dgHarnessWindow setFrame:frame display:NO];
    }
    [dgHarnessWeb loadRequest:[NSURLRequest requestWithURL:url]];
    dg_app_activate();
    [dgHarnessWindow makeKeyAndOrderFront:nil];
    return 1;
  }
}
