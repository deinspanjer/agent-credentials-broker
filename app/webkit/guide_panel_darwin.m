//go:build studio

#include "guide_panel_darwin.h"
#include "_cgo_export.h"

static NSString *const panelScheme = @"broker-panel";
static NSString *const panelHost = @"panel";
static NSString *const panelHandler = @"broker";
static const CGFloat panelWidth = 400;

typedef void (^PanelReply)(id reply, NSString *error);

@interface GuidePanelWindow ()
@property uintptr_t handle;
@property(copy) NSString *firstPage;
@end

static BOOL isPanelURL(NSURL *url) {
    return [url.scheme isEqualToString:panelScheme] && [url.host isEqualToString:panelHost] &&
           url.port == nil && url.user == nil && url.password == nil && [url.path hasPrefix:@"/"];
}

@implementation GuidePanelWindow

- (void)openURL:(NSURL *)url start:(NSString *)start visible:(BOOL)visible proxyPort:(int)proxyPort {
    WKWebViewConfiguration *configuration = [WKWebViewConfiguration new];
    configuration.websiteDataStore = guide_data_store(proxyPort);
    configuration.preferences.javaScriptCanOpenWindowsAutomatically = NO;
    [configuration setURLSchemeHandler:self forURLScheme:panelScheme];
    [configuration.userContentController addScriptMessageHandlerWithReply:self contentWorld:WKContentWorld.pageWorld name:panelHandler];
    self.panel = [[WKWebView alloc] initWithFrame:NSZeroRect configuration:configuration];
    self.panel.navigationDelegate = self;
    [super openURL:url start:start visible:visible proxyPort:proxyPort];
    [self.window.contentView addSubview:self.panel];

    NSURLComponents *address = [NSURLComponents new];
    address.scheme = panelScheme;
    address.host = panelHost;
    address.path = [@"/" stringByAppendingString:self.firstPage];
    [self.panel loadRequest:[NSURLRequest requestWithURL:address.URL]];
}

- (NSSize)initialContentSize {
    NSSize size = [super initialContentSize];
    size.width = [self widthOnScreen:size.width + panelWidth];
    return size;
}

- (NSSize)minimumContentSize {
    NSSize size = [super minimumContentSize];
    size.width = [self widthOnScreen:760 + panelWidth];
    return size;
}

- (CGFloat)widthOnScreen:(CGFloat)width {
    NSScreen *screen = NSScreen.mainScreen;
    return screen == nil ? width : MIN(width, screen.visibleFrame.size.width);
}

- (void)layoutViewsInRect:(NSRect)rect {
    NSRect panel, guide;
    NSDivideRect(rect, &panel, &guide, panelWidth, NSMaxXEdge);
    [super layoutViewsInRect:guide];
    self.panel.frame = panel;
}

- (void)pageAddressDidChange:(NSURL *)url {
    [super pageAddressDidChange:url];
    [self.panel evaluateJavaScript:@"window.guidePanel?.navigated()" inFrame:nil inContentWorld:WKContentWorld.pageWorld completionHandler:nil];
}

- (void)webView:(WKWebView *)webView decidePolicyForNavigationAction:(WKNavigationAction *)action decisionHandler:(void (^)(WKNavigationActionPolicy))decisionHandler {
    if (webView == self.panel) {
        decisionHandler(isPanelURL(action.request.URL) ? WKNavigationActionPolicyAllow : WKNavigationActionPolicyCancel);
        return;
    }
    [super webView:webView decidePolicyForNavigationAction:action decisionHandler:decisionHandler];
}

- (void)webView:(WKWebView *)webView startURLSchemeTask:(id<WKURLSchemeTask>)task {
    if (webView == self.panel) {
        guide_serve_asset(task, ^BOOL(char *name, void **bytes, size_t *length, char **mime) {
            return !self.closed && isPanelURL(task.request.URL) && goGuidePanelAsset(self.handle, name, bytes, length, mime);
        });
        return;
    }
    [super webView:webView startURLSchemeTask:task];
}

- (void)userContentController:(WKUserContentController *)controller
      didReceiveScriptMessage:(WKScriptMessage *)message
                 replyHandler:(PanelReply)replyHandler {
    WKSecurityOrigin *origin = message.frameInfo.securityOrigin;
    if (self.closed || message.webView != self.panel || !message.frameInfo.isMainFrame ||
        ![origin.protocol isEqualToString:panelScheme] || ![origin.host isEqualToString:panelHost] ||
        origin.port != 0 || ![message.body isKindOfClass:NSString.class]) {
        replyHandler(nil, @"The panel refused this message.");
        return;
    }
    NSData *data = [(NSString *)message.body dataUsingEncoding:NSUTF8StringEncoding];
    // The Go goroutine owns the reply block until it replies.
    goGuidePanelMessage(self.handle, (void *)data.bytes, data.length, (__bridge_retained void *)[replyHandler copy]);
}

- (void)closeViews {
    [self.panel stopLoading];
    [self.panel.configuration.userContentController removeAllScriptMessageHandlers];
    [self.panel removeFromSuperview];
    self.panel = nil;
    goGuidePanelClosed(self.handle);
    [super closeViews];
}

@end

void guide_panel_open(guide_open_options options, uintptr_t handle, const char *page) {
    NSString *firstPage = @(page);
    guide_open_window(GuidePanelWindow.class, options, ^(GuideWindow *guide) {
        GuidePanelWindow *window = (GuidePanelWindow *)guide;
        window.handle = handle;
        window.firstPage = firstPage;
    });
}

void guide_panel_reply(void *handler, const void *bytes, size_t length) {
    PanelReply reply = (__bridge_transfer PanelReply)handler;
    NSString *text = length == 0 ? @"" : [[NSString alloc] initWithBytes:bytes length:length encoding:NSUTF8StringEncoding];
    dispatch_async(dispatch_get_main_queue(), ^{
        if (text == nil) {
            reply(nil, @"The panel could not answer this message.");
            return;
        }
        reply(text, nil);
    });
}
