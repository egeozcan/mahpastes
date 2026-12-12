#import <AppKit/AppKit.h>
#import <ApplicationServices/ApplicationServices.h>
#import <WebKit/WebKit.h>
#include "_cgo_export.h"

static void qpMain(dispatch_block_t block) {
    if (NSThread.isMainThread) block();
    else dispatch_sync(dispatch_get_main_queue(), block);
}

@interface MPQuickPanel : NSPanel <WKScriptMessageHandlerWithReply, WKNavigationDelegate>
@property(nonatomic, retain) WKWebView *web;
@property(nonatomic, copy) NSString *pending;
@property(nonatomic) BOOL ready;
@property(nonatomic) int session;
@end

@implementation MPQuickPanel
- (BOOL)canBecomeKeyWindow { return YES; }
- (BOOL)canBecomeMainWindow { return NO; }
- (void)resignKeyWindow {
    [super resignKeyWindow];
    if (self.session) goQuickPasteBlur(self.session);
}
- (void)cancelOperation:(id)sender {
    if (self.session) goQuickPasteBlur(self.session);
}
- (void)userContentController:(WKUserContentController *)controller
      didReceiveScriptMessage:(WKScriptMessage *)message replyHandler:(void (^)(id, NSString *))reply {
    if (!message.frameInfo.mainFrame || ![message.body isKindOfClass:NSString.class]) {
        reply(nil, @"Invalid picker message.");
        return;
    }
    goQuickPasteRequest((char *)[message.body UTF8String], (void *)[reply copy]);
}
- (void)webView:(WKWebView *)web decidePolicyForNavigationAction:(WKNavigationAction *)action
        decisionHandler:(void (^)(WKNavigationActionPolicy))handler {
    BOOL local = !self.ready && [action.request.URL.absoluteString isEqualToString:@"about:blank"];
    handler(local ? WKNavigationActionPolicyAllow : WKNavigationActionPolicyCancel);
}
- (void)webView:(WKWebView *)web didFinishNavigation:(WKNavigation *)navigation {
    self.ready = YES;
    [self displayPicker];
}
- (void)webViewWebContentProcessDidTerminate:(WKWebView *)web {
    self.ready = NO;
    if (self.session) goQuickPasteBlur(self.session);
}
- (void)displayPicker {
    if (!self.ready || !self.pending) return;
    NSString *command = [NSString stringWithFormat:@"window.openQuickPaste(%@)", self.pending];
    self.pending = nil;
    [self.web evaluateJavaScript:command completionHandler:nil];
}
@end

// Singleton, like the Wails window. Hiding keeps WebKit warm between presses.
static MPQuickPanel *panel;
static NSRunningApplication *target;
static AXUIElementRef targetWindow;

static AXUIElementRef qpWindow(pid_t pid) {
    AXUIElementRef app = AXUIElementCreateApplication(pid);
    AXUIElementSetMessagingTimeout(app, 0.12);
    CFTypeRef value = NULL;
    AXUIElementCopyAttributeValue(app, kAXFocusedWindowAttribute, &value);
    CFRelease(app);
    return (AXUIElementRef)value;
}

char *qpCapture(int shortcut) {
    __block char *json = NULL;
    qpMain(^{
        [target release];
        target = nil;
        if (targetWindow) CFRelease(targetWindow);
        targetWindow = NULL;
        NSRunningApplication *front = NSWorkspace.sharedWorkspace.frontmostApplication;
        NSString *name = @"", *hint = @"";
        if (shortcut && front && front.processIdentifier != getpid()) {
            if (!AXIsProcessTrusted()) {
                hint = @"For direct paste, allow mahpastes in System Settings → Privacy & Security → Accessibility.";
            } else if ((targetWindow = qpWindow(front.processIdentifier))) {
                target = [front retain];
                name = front.localizedName ?: @"previous app";
            } else {
                hint = @"Cannot verify the destination window. Copy here, then press ⌘V there.";
            }
        }
        NSData *bytes = [NSJSONSerialization dataWithJSONObject:@{@"target":name,@"hint":hint} options:0 error:nil];
        json = strndup(bytes.bytes, bytes.length);
    });
    return json;
}

static NSRect qpFrame(CGFloat width, CGFloat height) {
    NSScreen *screen = NSScreen.mainScreen;
    for (NSScreen *candidate in NSScreen.screens) {
        if (NSPointInRect(NSEvent.mouseLocation, candidate.frame)) { screen = candidate; break; }
    }
    NSRect area = screen.visibleFrame;
    width = MIN(width, area.size.width);
    height = MIN(height, area.size.height);
    return NSMakeRect(round(NSMidX(area) - width / 2),
                      round(NSMinY(area) + (area.size.height - height) * 0.60), width, height);
}

void qpShow(const char *html, const char *info, int session) {
    qpMain(^{
        NSRect rect = qpFrame(580, 446);
        if (!panel) {
            panel = [[MPQuickPanel alloc] initWithContentRect:rect
                styleMask:NSWindowStyleMaskBorderless | NSWindowStyleMaskNonactivatingPanel
                backing:NSBackingStoreBuffered defer:NO];
            panel.floatingPanel = YES;
            panel.hidesOnDeactivate = NO;
            panel.releasedWhenClosed = NO;
            panel.level = NSFloatingWindowLevel;
            panel.collectionBehavior = NSWindowCollectionBehaviorCanJoinAllSpaces | NSWindowCollectionBehaviorFullScreenAuxiliary;
            panel.title = @"Quick Paste";
            panel.opaque = NO;
            panel.backgroundColor = NSColor.clearColor;
            panel.hasShadow = YES;
            WKWebViewConfiguration *config = [[[WKWebViewConfiguration alloc] init] autorelease];
            config.websiteDataStore = WKWebsiteDataStore.nonPersistentDataStore;
            [config.userContentController addScriptMessageHandlerWithReply:panel contentWorld:WKContentWorld.pageWorld name:@"quickPaste"];
            panel.web = [[[WKWebView alloc] initWithFrame:panel.contentView.bounds configuration:config] autorelease];
            panel.web.navigationDelegate = panel;
            panel.contentView = panel.web;
            panel.web.wantsLayer = YES;
            panel.web.layer.cornerRadius = 12;
            panel.web.layer.masksToBounds = YES;
        }
        [panel setFrame:rect display:NO];
        panel.session = session;
        panel.pending = [NSString stringWithUTF8String:info];
        if (!panel.ready && !panel.web.loading) [panel.web loadHTMLString:[NSString stringWithUTF8String:html] baseURL:nil];
        [panel makeKeyAndOrderFront:nil];
        [panel makeFirstResponder:panel.web];
        [panel displayPicker];
    });
}

void qpReply(void *token, const char *value, const char *error) {
    @autoreleasepool {
        void (^reply)(id, NSString *) = token;
        NSString *result = error ? nil : [NSString stringWithUTF8String:value];
        NSString *failure = error ? [NSString stringWithUTF8String:error] : nil;
        dispatch_async(dispatch_get_main_queue(), ^{ reply(result, failure); });
        [reply release];
    }
}

int qpFocused(void) {
    __block BOOL focused;
    qpMain(^{ focused = panel.isKeyWindow && panel.visible; });
    return focused;
}

void qpClose(void) {
    qpMain(^{
        panel.session = 0;
        panel.pending = nil;
        [panel orderOut:nil];
        if (panel.ready) [panel.web evaluateJavaScript:@"window.hideQuickPaste()" completionHandler:nil];
    });
}

unsigned long qpRevision(void) {
    @autoreleasepool { return NSPasteboard.generalPasteboard.changeCount; }
}

int qpHeld(void) {
    CGEventFlags flags = CGEventSourceFlagsState(kCGEventSourceStateCombinedSessionState);
    return (flags & (kCGEventFlagMaskCommand | kCGEventFlagMaskControl | kCGEventFlagMaskShift | kCGEventFlagMaskAlternate)) != 0;
}

// A nonactivating panel leaves the original application frontmost. Never
// activate a target or post a session-wide event if the user moved elsewhere.
int qpSend(unsigned long revision, int key) {
    __block BOOL sent = NO;
    qpMain(^{
        if (!target || target.terminated || !targetWindow || !AXIsProcessTrusted()) return;
        pid_t pid = target.processIdentifier;
        AXUIElementRef current = qpWindow(pid);
        if (!current) return;
        BOOL same = CFEqual(current, targetWindow);
        CFRelease(current);
        if (!same) return;
        CGEventRef down = CGEventCreateKeyboardEvent(NULL, key, true);
        CGEventRef up = CGEventCreateKeyboardEvent(NULL, key, false);
        if (down && up && !qpHeld() && qpRevision() == revision &&
            [target isEqual:NSWorkspace.sharedWorkspace.frontmostApplication]) {
            CGEventSetFlags(down, kCGEventFlagMaskCommand);
            CGEventSetFlags(up, kCGEventFlagMaskCommand);
            CGEventPostToPid(pid, down);
            CGEventPostToPid(pid, up);
            sent = YES;
        }
        if (down) CFRelease(down);
        if (up) CFRelease(up);
    });
    return sent;
}

void qpNotice(const char *message) {
    qpMain(^{
        NSPanel *notice = [[[NSPanel alloc] initWithContentRect:qpFrame(420,48)
            styleMask:NSWindowStyleMaskNonactivatingPanel | NSWindowStyleMaskBorderless
            backing:NSBackingStoreBuffered defer:NO] autorelease];
        notice.level = NSFloatingWindowLevel;
        notice.hidesOnDeactivate = NO;
        notice.ignoresMouseEvents = YES;
        NSTextField *label = [NSTextField labelWithString:[NSString stringWithUTF8String:message]];
        label.frame = NSInsetRect(notice.contentView.bounds,10,14);
        label.alignment = NSTextAlignmentCenter;
        [notice.contentView addSubview:label];
        [notice orderFrontRegardless];
        dispatch_after(dispatch_time(DISPATCH_TIME_NOW, 2*NSEC_PER_SEC), dispatch_get_main_queue(), ^{
            [notice orderOut:nil];
        });
    });
}
