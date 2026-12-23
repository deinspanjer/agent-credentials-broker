//go:build studio

#include "studio_window_darwin.h"
#include "webkit_darwin.h"
#include "_cgo_export.h"

static NSString *const panelScheme = @"broker-panel";
static NSString *const panelHost = @"panel";
typedef void (^StudioReply)(id reply, NSString *error);

static BOOL isPanelURL(NSURL *url) {
    return [url.scheme isEqualToString:panelScheme] && [url.host isEqualToString:panelHost] &&
           url.port == nil && url.user == nil && url.password == nil && [url.path hasPrefix:@"/"];
}

@implementation StudioColumn {
    uintptr_t _handle;
}

- (instancetype)initWithHandle:(uintptr_t)handle page:(NSString *)page proxyPort:(int)proxyPort {
    self = [super init];
    if (self) {
        _handle = handle;
        WKWebViewConfiguration *configuration = [WKWebViewConfiguration new];
        configuration.websiteDataStore = guide_data_store(proxyPort);
        configuration.preferences.javaScriptCanOpenWindowsAutomatically = NO;
        [configuration setURLSchemeHandler:self forURLScheme:panelScheme];
        [configuration.userContentController addScriptMessageHandlerWithReply:self contentWorld:WKContentWorld.pageWorld name:@"broker"];
        _view = [[WKWebView alloc] initWithFrame:NSZeroRect configuration:configuration];
        _view.navigationDelegate = self;
        NSURLComponents *address = [NSURLComponents new];
        address.scheme = panelScheme;
        address.host = panelHost;
        address.path = [@"/" stringByAppendingString:page];
        [_view loadRequest:[NSURLRequest requestWithURL:address.URL]];
    }
    return self;
}

- (void)webView:(WKWebView *)view decidePolicyForNavigationAction:(WKNavigationAction *)action decisionHandler:(void (^)(WKNavigationActionPolicy))decide {
    decide(isPanelURL(action.request.URL) ? WKNavigationActionPolicyAllow : WKNavigationActionPolicyCancel);
}

- (void)webView:(WKWebView *)view startURLSchemeTask:(id<WKURLSchemeTask>)task {
    guide_serve_asset(task, ^BOOL(char *name, void **bytes, size_t *length, char **mime) {
        return view == self.view && isPanelURL(task.request.URL) && goStudioAsset(self->_handle, name, bytes, length, mime);
    });
}

- (void)webView:(WKWebView *)view stopURLSchemeTask:(id<WKURLSchemeTask>)task {
}

- (void)userContentController:(WKUserContentController *)controller didReceiveScriptMessage:(WKScriptMessage *)message replyHandler:(StudioReply)reply {
    WKSecurityOrigin *origin = message.frameInfo.securityOrigin;
    if (!_handle || message.webView != self.view || !message.frameInfo.isMainFrame ||
        ![origin.protocol isEqualToString:panelScheme] || ![origin.host isEqualToString:panelHost] ||
        origin.port != 0 || ![message.body isKindOfClass:NSString.class]) {
        reply(nil, @"The panel refused this message.");
        return;
    }
    NSData *data = [(NSString *)message.body dataUsingEncoding:NSUTF8StringEncoding];
    goStudioMessage(_handle, (void *)data.bytes, data.length, (__bridge_retained void *)[reply copy]);
}

- (void)close {
    [_view stopLoading];
    [_view.configuration.userContentController removeAllScriptMessageHandlers];
    _view.navigationDelegate = nil;
    [_view removeFromSuperview];
    _view = nil;
    goStudioClosed(_handle);
    _handle = 0;
}
@end

void studio_reply(void *handler, const void *bytes, size_t length) {
    StudioReply reply = (__bridge_transfer StudioReply)handler;
    NSString *text = length == 0 ? @"" : [[NSString alloc] initWithBytes:bytes length:length encoding:NSUTF8StringEncoding];
    dispatch_async(dispatch_get_main_queue(), ^{
        if (!text) {
            reply(nil, @"The panel could not answer this message.");
            return;
        }
        reply(text, nil);
    });
}

@interface StudioWindow ()
@property(strong) NSView *separator;
@property(strong) NSStackView *note;
@end

@implementation StudioWindow

- (void)openVisible:(BOOL)visible proxyPort:(int)port {
    NSScreen *screen = NSScreen.mainScreen;
    NSSize available = screen ? screen.visibleFrame.size : NSMakeSize(1500, 820);
    NSRect frame = NSMakeRect(0, 0, MIN(1500, available.width), MIN(820, available.height));
    self.window = [[NSWindow alloc] initWithContentRect:frame
                                              styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable | NSWindowStyleMaskMiniaturizable | NSWindowStyleMaskResizable
                                                backing:NSBackingStoreBuffered defer:NO];
    self.window.releasedWhenClosed = NO;
    self.window.restorable = NO;
    self.window.contentMinSize = NSMakeSize(MIN(1160, available.width), 480);
    self.window.title = self.title;
    self.column = [[StudioColumn alloc] initWithHandle:self.handle page:self.firstPage proxyPort:port];
    self.right = [NSView new];
    self.separator = [NSView new];
    self.separator.wantsLayer = YES;
    self.separator.layer.backgroundColor = NSColor.separatorColor.CGColor;
    for (NSView *view in @[self.column.view, self.separator, self.right]) {
        [self.window.contentView addSubview:view];
    }
    NSTextField *heading = [NSTextField labelWithString:@"Nothing is open"];
    heading.font = [NSFont boldSystemFontOfSize:NSFont.systemFontSize];
    NSTextField *body = [NSTextField wrappingLabelWithString:@"Open a guide or a draft, or explore a site. Its page loads here in a new session, signed out."];
    body.alignment = NSTextAlignmentCenter;
    heading.textColor = body.textColor = NSColor.secondaryLabelColor;
    self.note = [NSStackView stackViewWithViews:@[heading, body]];
    self.note.orientation = NSUserInterfaceLayoutOrientationVertical;
    self.note.alignment = NSLayoutAttributeCenterX;
    self.note.translatesAutoresizingMaskIntoConstraints = NO;
    [self.right addSubview:self.note];
    [NSLayoutConstraint activateConstraints:@[
        [self.note.centerXAnchor constraintEqualToAnchor:self.right.centerXAnchor],
        [self.note.centerYAnchor constraintEqualToAnchor:self.right.centerYAnchor],
        [self.note.widthAnchor constraintLessThanOrEqualToAnchor:self.right.widthAnchor],
    ]];
    NSApp.mainMenu = mainMenu(self.title);
    self.closeItem = [NSApp.windowsMenu itemWithTitle:@"Close"];
    self.closeItem.target = self;
    self.closeItem.action = @selector(closeFromMenu:);
    self.window.delegate = self;
    [self layout];
    if (visible) {
        [self.window center];
        [self.window makeKeyAndOrderFront:nil];
        if (@available(macOS 14, *)) {
            [NSApp activate];
        } else {
            [NSApp activateIgnoringOtherApps:YES];
        }
    }
}

- (void)layout {
    NSRect left, divider, right;
    NSDivideRect(self.window.contentView.bounds, &left, &right, 400, NSMinXEdge);
    NSDivideRect(right, &divider, &right, 1, NSMinXEdge);
    self.column.view.frame = left;
    self.separator.frame = divider;
    self.right.frame = right;
    NSView *content = self.guide.page.superview;
    content.frame = self.right.bounds;
    [self.guide layoutViewsInRect:content.bounds];
}

- (void)windowDidResize:(NSNotification *)notification {
    [self layout];
}

- (BOOL)validateMenuItem:(NSMenuItem *)item {
    if (item == self.closeItem && self.window) {
        item.title = goStudioBackToHome(self.handle, 0) ? @"Back to Home" : @"Close";
    }
    return YES;
}

- (void)closeFromMenu:(id)sender {
    if (self.window && !goStudioBackToHome(self.handle, 1)) {
        [self.window performClose:sender];
    }
}

- (void)windowWillClose:(NSNotification *)notification {
    [self.guide dismiss];
    [self.column close];
    self.closeItem.target = nil;
    self.window.delegate = nil;
    self.window = nil;
}

- (void)applicationDidFinishLaunching:(NSNotification *)notification {
    [self openVisible:YES proxyPort:0];
}

- (BOOL)applicationShouldTerminateAfterLastWindowClosed:(NSApplication *)sender {
    return YES;
}
@end

@interface StudioGuideWindow : GuideWindow
@property(weak) StudioWindow *studio;
@property(copy) NSString *startScript;
@end

@implementation StudioGuideWindow

- (void)openURL:(NSURL *)url visible:(BOOL)visible proxyPort:(int)proxyPort {
    // The request crossed the main queue. The studio may already be closed,
    // or another guide may have taken the right side.
    if (!self.studio.window || self.studio.guide) {
        [self finishClosing];
        return;
    }
    self.studio.guide = self;
    // The left column can inspect a recipe that has no usable site.
    // Keep the right side empty and retain the guide for its close callback.
    if (![url.scheme.lowercaseString isEqualToString:@"https"] || !url.host.length) {
        return;
    }
    [super openURL:url visible:visible proxyPort:proxyPort];
}

- (NSArray<WKUserScript *> *)pageUserScripts {
    if (self.startScript == nil) {
        return @[];
    }
    return @[[[WKUserScript alloc] initWithSource:self.startScript
                                   injectionTime:WKUserScriptInjectionTimeAtDocumentStart
                                forMainFrameOnly:YES
                                  inContentWorld:self.world]];
}

- (void)presentContent:(NSView *)content visible:(BOOL)visible {
    StudioWindow *studio = self.studio;
    StudioAddressBar *bar = [[StudioAddressBar alloc] initWithHandle:studio.handle];
    __weak StudioGuideWindow *weakGuide = self;
    __weak StudioWindow *weakStudio = studio;
    bar.loadAddress = ^(NSURL *url) {
        StudioGuideWindow *guide = weakGuide;
        [guide loadPage:[NSURLRequest requestWithURL:url]];
        [guide.studio.window makeFirstResponder:guide.page];
    };
    bar.layoutChanged = ^{ [weakStudio layout]; };
    studio.addressBar = bar;
    [content addSubview:bar];
    studio.note.hidden = YES;
    [studio.right addSubview:content];
    [studio layout];
    [studio.window makeFirstResponder:self.page];
}

- (void)layoutViewsInRect:(NSRect)rect {
    StudioAddressBar *bar = self.studio.addressBar;
    NSRect address, guide;
    NSDivideRect(rect, &address, &guide, bar.height, NSMaxYEdge);
    bar.frame = address;
    [super layoutViewsInRect:guide];
}

- (void)pageLoadDidStart:(NSURL *)url {
    [self.studio.addressBar loadingAddress:url];
    [self.studio.column.view evaluateJavaScript:@"window.guidePanel?.navigated()" completionHandler:nil];
}

- (void)pageLoadDidFail {
    [self.studio.addressBar loadFailed];
}

- (void)pageAddressDidChange:(NSURL *)url {
    [super pageAddressDidChange:url];
    StudioWindow *studio = self.studio;
    NSString *host = url.host;
    studio.window.title = host.length && [self.title caseInsensitiveCompare:host] != NSOrderedSame
        ? [NSString stringWithFormat:@"%@ · %@ · %@", studio.title, self.title, host]
        : [NSString stringWithFormat:@"%@ · %@", studio.title, self.title];
    [studio.column.view evaluateJavaScript:@"window.guidePanel?.navigated()" completionHandler:nil];
}

- (void)pageDocumentDidActivate:(NSURL *)url {
    [self.studio.addressBar showDocument:url];
    goStudioDocumentActivated(self.ident);
    [self.studio.column.view evaluateJavaScript:@"window.guidePanel?.navigated()" completionHandler:nil];
}

- (void)panelChanged {
    [self.studio.column.view evaluateJavaScript:@"window.guidePanel?.changed()" completionHandler:nil];
}

- (void)dismiss {
    if (self.closed) {
        return;
    }
    StudioWindow *studio = self.studio;
    [self.page.superview removeFromSuperview];
    studio.addressBar = nil;
    studio.guide = nil;
    studio.note.hidden = NO;
    studio.window.title = studio.title;
    [studio.window makeFirstResponder:studio.column.view];
    [self finishClosing];
    [studio.column.view evaluateJavaScript:@"window.guidePanel?.closed()" completionHandler:nil];
}
@end

void studio_panel_changed(uint64_t ident) {
    dispatch_async(dispatch_get_main_queue(), ^{
        GuideWindow *guide = guideFor(ident);
        if ([guide isKindOfClass:StudioGuideWindow.class]) {
            [(StudioGuideWindow *)guide panelChanged];
        }
    });
}

static StudioWindow *runningStudio;

void studio_run(uintptr_t handle, const char *title, const char *page) {
    @autoreleasepool {
        [NSApplication sharedApplication];
        NSApp.activationPolicy = NSApplicationActivationPolicyRegular;
        runningStudio = [StudioWindow new];
        runningStudio.title = @(title);
        runningStudio.firstPage = @(page);
        runningStudio.handle = handle;
        NSApp.delegate = runningStudio;
        [NSApp run];
    }
}

void studio_open_guide(guide_open_options options, const char *start, StudioWindow *(^destination)(void)) {
    NSString *startScript = start ? @(start) : nil;
    guide_open_window(StudioGuideWindow.class, options, ^(GuideWindow *guide) {
        StudioGuideWindow *studioGuide = (StudioGuideWindow *)guide;
        studioGuide.studio = destination();
        studioGuide.startScript = startScript;
    });
}

void OpenGuideInStudio(guide_open_options options, const char *start) {
    studio_open_guide(options, start, ^{ return runningStudio; });
}

void guide_run(uint64_t ident, uint64_t token, uint64_t page, const char *body, const char *input) {
    NSString *function = @(body);
    NSString *argument = @(input);
    dispatch_async(dispatch_get_main_queue(), ^{
        GuideWindow *guide = guideFor(ident);
        if (guide == nil || guide.pageRevision != page) {
            goGuideRun(token, NULL, 0, 0);
            return;
        }
        [guide evaluatePage:function input:argument completion:^(NSString *result) {
            NSData *data = [result dataUsingEncoding:NSUTF8StringEncoding];
            goGuideRun(token, (void *)data.bytes, data.length, result != nil);
        }];
    });
}
