#import <Network/Network.h>
#include <signal.h>
#include "guide_darwin.h"
#include "_cgo_export.h"

// The strip loads from broker-guide://strip/, served from Go's embedded
// files. Only its main frame reaches Go, and only through the "guide"
// handler. The page view has no handler at all: the provider's page can
// call nothing of the app.
static NSString *const stripScheme = @"broker-guide";
static NSString *const stripHost = @"strip";
static NSString *const stripHandler = @"guide";
static const CGFloat stripHeight = 150;

static BOOL isStripURL(NSURL *url) {
    return [url.scheme isEqualToString:stripScheme] && [url.host isEqualToString:stripHost];
}

@interface GuideWindow ()
// WebKit's URL can refer to a provisional load. Keep the committed document
// separately, including when a navigation away from it fails.
@property(strong) NSURL *documentURL;
@property(strong) WKNavigation *pageNavigation;
@property(strong) WKNavigation *openingNavigation;
@property BOOL provisional;
@property(readwrite) uint64_t pageRevision;
@property uint64_t documentIdentity;
@end

static NSMutableDictionary<NSNumber *, GuideWindow *> *guides;

GuideWindow *guideFor(uint64_t ident) {
    return guides[@(ident)];
}

static void sendString(void (*send)(uint64_t, void *, size_t), uint64_t ident, NSString *text) {
    NSData *data = [text dataUsingEncoding:NSUTF8StringEncoding];
    send(ident, (void *)data.bytes, data.length);
}

WKWebsiteDataStore *guide_data_store(int proxyPort) {
    WKWebsiteDataStore *store = WKWebsiteDataStore.nonPersistentDataStore;
    if (proxyPort > 0) {
        if (@available(macOS 14, *)) {
            nw_endpoint_t endpoint = nw_endpoint_create_host("127.0.0.1", [NSString stringWithFormat:@"%d", proxyPort].UTF8String);
            store.proxyConfigurations = @[ nw_proxy_config_create_http_connect(endpoint, NULL) ];
        }
    }
    return store;
}

@implementation GuideWindow

- (void)openURL:(NSURL *)url visible:(BOOL)visible proxyPort:(int)proxyPort {
    // The strip: the app's own view.
    WKWebViewConfiguration *stripConfiguration = [WKWebViewConfiguration new];
    stripConfiguration.websiteDataStore = WKWebsiteDataStore.nonPersistentDataStore;
    [stripConfiguration setURLSchemeHandler:self forURLScheme:stripScheme];
    [stripConfiguration.userContentController addScriptMessageHandler:self contentWorld:WKContentWorld.pageWorld name:stripHandler];

    // The page: the provider's own page, in a data store that lives in
    // memory and ends with this window.
    self.world = [WKContentWorld worldWithName:@"guide"];
    WKWebViewConfiguration *pageConfiguration = [WKWebViewConfiguration new];
    for (WKUserScript *script in [self pageUserScripts]) {
        [pageConfiguration.userContentController addUserScript:script];
    }
    pageConfiguration.websiteDataStore = guide_data_store(proxyPort);
    pageConfiguration.preferences.javaScriptCanOpenWindowsAutomatically = NO;

    NSView *content = [NSView new];
    self.strip = [[WKWebView alloc] initWithFrame:NSZeroRect configuration:stripConfiguration];
    self.strip.navigationDelegate = self;
    self.page = [[WKWebView alloc] initWithFrame:NSZeroRect configuration:pageConfiguration];
    self.page.navigationDelegate = self;
    self.page.UIDelegate = self;
    self.page.allowsLinkPreview = NO;
    [self.page addObserver:self forKeyPath:@"URL" options:NSKeyValueObservingOptionNew context:NULL];
    [content addSubview:self.page];
    [content addSubview:self.strip];
    [self presentContent:content visible:visible];

    [self.strip loadRequest:[NSURLRequest requestWithURL:[NSURL URLWithString:[NSString stringWithFormat:@"%@://%@/index.html", stripScheme, stripHost]]]];
    [self loadOpeningPage:url];

    // Read the page again each second, so a field the user sets counts.
    uint64_t ident = self.ident;
    self.timer = [NSTimer scheduledTimerWithTimeInterval:1.0 repeats:YES block:^(NSTimer *timer) {
        goGuideTick(ident);
    }];
}

- (NSArray<WKUserScript *> *)pageUserScripts {
    return @[];
}

- (void)presentContent:(NSView *)content visible:(BOOL)visible {
    self.window = [[NSWindow alloc] initWithContentRect:NSMakeRect(0, 0, 1100, 820)
                                              styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable | NSWindowStyleMaskMiniaturizable | NSWindowStyleMaskResizable
                                                backing:NSBackingStoreBuffered
                                                  defer:NO];
    self.window.releasedWhenClosed = NO;
    self.window.delegate = self;
    self.window.contentMinSize = NSMakeSize(640, 480);
    self.window.title = self.title;
    self.window.contentView = content;
    [self layoutViewsInRect:content.bounds];
    if (visible) {
        [self.window center];
        [self.window makeKeyAndOrderFront:nil];
    }
}

- (void)layoutViewsInRect:(NSRect)rect {
    NSRect strip, page;
    NSDivideRect(rect, &strip, &page, stripHeight, NSMaxYEdge);
    self.strip.frame = strip;
    self.page.frame = page;
}

- (void)windowDidResize:(NSNotification *)notification {
    [self layoutViewsInRect:self.window.contentView.bounds];
}

- (void)loadPage:(NSURLRequest *)request {
    self.openingNavigation = nil;
    NSURL *url = request.URL;
    if (url.fragment != nil && self.documentURL != nil && ![url isEqual:self.documentURL]) {
        NSURLComponents *next = [NSURLComponents componentsWithURL:url resolvingAgainstBaseURL:YES];
        NSURLComponents *current = [NSURLComponents componentsWithURL:self.documentURL resolvingAgainstBaseURL:YES];
        next.fragment = current.fragment = nil;
        if ([next.URL isEqual:current.URL]) {
            // WebKit cancels a provisional load for a fragment change
            // without starting a new navigation.
            self.provisional = NO;
            self.pageNavigation = nil;
            [self.page loadRequest:request];
            return;
        }
    }
    // loadRequest changes URL before WebKit sends its provisional callback.
    // Revoke access to the old document synchronously.
    self.provisional = YES;
    self.pageNavigation = [self.page loadRequest:request];
    goGuideLoading(self.ident);
    [self pageLoadDidStart:url];
}

- (void)loadOpeningPage:(NSURL *)url {
    [self loadPage:[NSURLRequest requestWithURL:url]];
    self.openingNavigation = self.pageNavigation;
}

- (void)observeValueForKeyPath:(NSString *)keyPath ofObject:(id)object change:(NSDictionary *)change context:(void *)context {
    if (object != self.page || self.closed) {
        return;
    }
    [self pageAddressDidChange:self.page.URL];
}

- (void)pageAddressDidChange:(NSURL *)url {
    self.window.title = url.host.length ? [NSString stringWithFormat:@"%@ · %@", self.title, url.host] : self.title;
    if (![self.documentURL isEqual:url]) {
        uint64_t revision = ++self.pageRevision;
        sendString(goGuideNavigated, self.ident, url.absoluteString ?: @"");
        // WebKit updates URL before calling didStartProvisionalNavigation.
        // Let that callback run first. For a same-document change, reconcile
        // the latest URL even if it has already come back to documentURL.
        dispatch_async(dispatch_get_main_queue(), ^{
            if (!self.closed && !self.provisional && self.documentURL != nil && self.pageRevision == revision) {
                [self activateDocument:self.page.URL];
            }
        });
    }
}

- (void)activateDocument:(NSURL *)url {
    [self activateDocument:url event:GuideDocumentCurrent];
}

- (void)activateDocument:(NSURL *)url event:(guide_document_event)event {
    self.documentURL = url;
    self.pageRevision++;
    [self readDocumentWithEvent:event];
    [self pageDocumentDidActivate:url];
}

- (void)pageDocumentDidActivate:(NSURL *)url {
}

- (void)pageLoadDidStart:(NSURL *)url {
}

- (void)pageLoadDidFail {
}

- (void)readDocument {
    [self readDocumentWithEvent:GuideDocumentCurrent];
}

- (void)readDocumentWithEvent:(guide_document_event)event {
    NSURL *url = self.documentURL;
    goGuideDocument(self.ident, url == nil ? 0 : self.pageRevision, url == nil ? 0 : self.documentIdentity,
                    (char *)(url.absoluteString ?: @"").UTF8String, event);
}

- (BOOL)canEvaluatePage {
    return !self.closed && !self.provisional &&
           self.documentURL != nil && [self.documentURL isEqual:self.page.URL];
}

// All page calls share the same check at dispatch and at completion. WebKit
// can announce a new URL while still evaluating against the old document.
- (void)evaluatePage:(NSString *)body input:(NSString *)input completion:(void (^)(NSString *))completion {
    if (![self canEvaluatePage]) {
        completion(nil);
        return;
    }
    uint64_t revision = self.pageRevision;
    // NSURL can percent-encode characters that location.href leaves raw.
    // Escape both forms without decoding existing escapes into delimiters.
    NSString *guard = @"{\n"
                      "  const canonical = url => {\n"
                      "    const [base, ...fragment] = encodeURI(url).replace(/%25([0-9a-f]{2})/gi, '%$1').split('#');\n"
                      "    return fragment.length ? base + '#' + fragment.join('%23') : base;\n"
                      "  };\n"
                      "  if (canonical(location.href) !== canonical(new URL(documentURL).href)) return null;\n"
                      "}\n";
    NSString *function = [guard stringByAppendingString:body];
    [self.page callAsyncJavaScript:function
                        arguments:@{@"input": input, @"documentURL": self.documentURL.absoluteString}
                           inFrame:nil
                    inContentWorld:self.world
                  completionHandler:^(id result, NSError *error) {
        if (error != nil || ![result isKindOfClass:NSString.class] || revision != self.pageRevision || ![self canEvaluatePage]) {
            completion(nil);
            return;
        }
        completion(result);
    }];
}

// The page loads only HTTPS addresses, and about: documents in subframes.
// The strip loads only its own files.
- (void)webView:(WKWebView *)webView decidePolicyForNavigationAction:(WKNavigationAction *)action decisionHandler:(void (^)(WKNavigationActionPolicy))decisionHandler {
    NSURL *url = action.request.URL;
    if (webView == self.strip) {
        decisionHandler(isStripURL(url) ? WKNavigationActionPolicyAllow : WKNavigationActionPolicyCancel);
        return;
    }
    BOOL https = [url.scheme isEqualToString:@"https"];
    BOOL subframeAbout = [url.scheme isEqualToString:@"about"] && !action.targetFrame.isMainFrame && action.targetFrame != nil;
    if (https && action.targetFrame.isMainFrame) {
        [self noteFormSubmission:action];
    }
    decisionHandler(https || subframeAbout ? WKNavigationActionPolicyAllow : WKNavigationActionPolicyCancel);
}

- (void)noteFormSubmission:(WKNavigationAction *)action {
    if (action.navigationType == WKNavigationTypeFormSubmitted || action.navigationType == WKNavigationTypeFormResubmitted) {
        goGuideFormSubmitted(self.ident, (char *)(action.sourceFrame.request.URL.absoluteString ?: @"").UTF8String);
    }
}

- (void)webView:(WKWebView *)webView decidePolicyForNavigationResponse:(WKNavigationResponse *)response decisionHandler:(void (^)(WKNavigationResponsePolicy))decisionHandler {
    decisionHandler(response.canShowMIMEType ? WKNavigationResponsePolicyAllow : WKNavigationResponsePolicyCancel);
}

- (void)webView:(WKWebView *)webView didStartProvisionalNavigation:(WKNavigation *)navigation {
    if (webView == self.page && !self.closed && !(self.provisional && self.pageNavigation == navigation)) {
        self.openingNavigation = nil;
        self.pageNavigation = navigation;
        self.provisional = YES;
        goGuideLoading(self.ident);
        [self pageLoadDidStart:webView.URL];
    }
}

- (void)webView:(WKWebView *)webView didCommitNavigation:(WKNavigation *)navigation {
    if (webView == self.page && !self.closed && self.pageNavigation == navigation) {
        self.provisional = NO;
        self.documentIdentity = self.pageRevision + 1;
        guide_document_event event = self.openingNavigation == navigation ? GuideOpeningArrived : GuideDocumentCurrent;
        self.openingNavigation = nil;
        [self activateDocument:webView.URL event:event];
    }
}

- (void)webView:(WKWebView *)webView didFinishNavigation:(WKNavigation *)navigation {
    if (webView == self.page && !self.closed && self.pageNavigation == navigation && !self.provisional) {
        self.pageNavigation = nil;
        [self readDocument];
    }
}

- (void)webView:(WKWebView *)webView didFailProvisionalNavigation:(WKNavigation *)navigation withError:(NSError *)error {
    if (webView == self.page && !self.closed && self.pageNavigation == navigation && self.provisional) {
        self.pageNavigation = nil;
        self.provisional = NO;
        guide_document_event event = self.openingNavigation == navigation ? GuideOpeningFailed : GuideDocumentCurrent;
        self.openingNavigation = nil;
        // WebKit restores the retained document's URL before this callback.
        // It may include a history change made while the request was pending.
        [self activateDocument:self.documentURL != nil ? webView.URL : nil event:event];
        [self pageLoadDidFail];
    }
}

- (void)webView:(WKWebView *)webView didFailNavigation:(WKNavigation *)navigation withError:(NSError *)error {
    if (webView == self.page && !self.closed && self.pageNavigation == navigation && !self.provisional) {
        self.pageNavigation = nil;
        [self readDocument];
    }
}

// A link that opens a new window opens in the page view, if it is HTTPS.
- (WKWebView *)webView:(WKWebView *)webView createWebViewWithConfiguration:(WKWebViewConfiguration *)configuration forNavigationAction:(WKNavigationAction *)action windowFeatures:(WKWindowFeatures *)features {
    if (webView == self.page && [action.request.URL.scheme isEqualToString:@"https"]) {
        [self noteFormSubmission:action];
        [self loadPage:action.request];
    }
    return nil;
}

- (void)webView:(WKWebView *)webView didReceiveAuthenticationChallenge:(NSURLAuthenticationChallenge *)challenge completionHandler:(void (^)(NSURLSessionAuthChallengeDisposition, NSURLCredential *))completionHandler {
    // Tests trust exactly one server certificate. Otherwise WebKit decides.
    if (self.anchor == nil || ![challenge.protectionSpace.authenticationMethod isEqualToString:NSURLAuthenticationMethodServerTrust]) {
        completionHandler(NSURLSessionAuthChallengePerformDefaultHandling, nil);
        return;
    }
    SecTrustRef trust = challenge.protectionSpace.serverTrust;
    NSArray *chain = CFBridgingRelease(SecTrustCopyCertificateChain(trust));
    NSData *leaf = chain.count ? CFBridgingRelease(SecCertificateCopyData((__bridge SecCertificateRef)chain[0])) : nil;
    if ([leaf isEqualToData:self.anchor]) {
        completionHandler(NSURLSessionAuthChallengeUseCredential, [NSURLCredential credentialForTrust:trust]);
    } else {
        completionHandler(NSURLSessionAuthChallengeCancelAuthenticationChallenge, nil);
    }
}

- (void)userContentController:(WKUserContentController *)controller didReceiveScriptMessage:(WKScriptMessage *)message {
    WKSecurityOrigin *origin = message.frameInfo.securityOrigin;
    if (self.closed || message.webView != self.strip || !message.frameInfo.isMainFrame || ![origin.protocol isEqualToString:stripScheme] ||
        ![origin.host isEqualToString:stripHost] || ![message.body isKindOfClass:NSString.class]) {
        return;
    }
    sendString(goGuideStrip, self.ident, message.body);
}

- (void)webView:(WKWebView *)webView startURLSchemeTask:(id<WKURLSchemeTask>)task {
    guide_serve_asset(task, ^BOOL(char *name, void **bytes, size_t *length, char **mime) {
        return isStripURL(task.request.URL) && goGuideAsset(name, bytes, length, mime);
    });
}

- (void)webView:(WKWebView *)webView stopURLSchemeTask:(id<WKURLSchemeTask>)task {
}

- (void)windowWillClose:(NSNotification *)notification {
    [self finishClosing];
}

- (void)dismiss {
    [self.window close];
}

- (void)finishClosing {
    if (self.closed) {
        return;
    }
    self.closed = YES;
    [self closeViews];
    [self.page removeFromSuperview];
    [self.strip removeFromSuperview];
    self.page.navigationDelegate = nil;
    self.page.UIDelegate = nil;
    self.strip.navigationDelegate = nil;
    self.page = nil;
    self.strip = nil;
    [guides removeObjectForKey:@(self.ident)];
    goGuideClosed(self.ident);
}

- (void)closeViews {
    [self.timer invalidate];
    [self.page removeObserver:self forKeyPath:@"URL"];
    [self.page stopLoading];
    [self.strip.configuration.userContentController removeAllScriptMessageHandlers];
}

@end

void guide_open(guide_open_options options) {
    guide_open_window(GuideWindow.class, options, nil);
}

void guide_open_window(Class windowClass, guide_open_options options, void (^configure)(GuideWindow *)) {
    NSString *windowTitle = @(options.title);
    NSURL *address = [NSURL URLWithString:@(options.url)];
    NSData *trusted = options.anchor ? [NSData dataWithBytes:options.anchor length:options.anchorLength] : nil;
    uint64_t ident = options.id;
    BOOL visible = options.visible;
    int proxyPort = options.proxyPort;
    dispatch_async(dispatch_get_main_queue(), ^{
        if (guides == nil) {
            guides = [NSMutableDictionary new];
        }
        GuideWindow *guide = [windowClass new];
        guide.ident = ident;
        guide.title = windowTitle;
        guide.anchor = trusted;
        guides[@(ident)] = guide;
        if (configure != nil) {
            configure(guide);
        }
        [guide openURL:address visible:visible proxyPort:proxyPort];
    });
}

void guide_serve_asset(id<WKURLSchemeTask> task, BOOL (^read)(char *, void **, size_t *, char **)) {
    NSURL *url = task.request.URL;
    void *bytes = NULL;
    size_t length = 0;
    char *mime = NULL;
    if (url.path.length < 2 ||
        !read((char *)[url.path substringFromIndex:1].UTF8String, &bytes, &length, &mime)) {
        [task didFailWithError:[NSError errorWithDomain:NSURLErrorDomain code:NSURLErrorFileDoesNotExist userInfo:nil]];
        return;
    }
    NSData *data = [NSData dataWithBytesNoCopy:bytes length:length freeWhenDone:YES];
    NSDictionary *headers = @{
        @"Content-Type" : @(mime),
        @"Content-Length" : [NSString stringWithFormat:@"%zu", length],
    };
    free(mime);
    [task didReceiveResponse:[[NSHTTPURLResponse alloc] initWithURL:url statusCode:200 HTTPVersion:@"HTTP/1.1" headerFields:headers]];
    [task didReceiveData:data];
    [task didFinish];
}

void guide_call(uint64_t ident, uint64_t seq, const char *body, const char *input) {
    NSString *function = @(body);
    NSString *argument = @(input);
    dispatch_async(dispatch_get_main_queue(), ^{
        GuideWindow *guide = guideFor(ident);
        if (guide == nil || guide.closed) {
            return;
        }
        if (![guide canEvaluatePage] ||
            !goGuideCanCall(ident, seq, (char *)guide.documentURL.absoluteString.UTF8String, (char *)argument.UTF8String)) {
            goGuideResult(ident, seq, NULL, 0, 0);
            return;
        }
        [guide evaluatePage:function input:argument completion:^(NSString *result) {
            NSData *data = [result dataUsingEncoding:NSUTF8StringEncoding];
            goGuideResult(ident, seq, (void *)data.bytes, data.length, result != nil);
        }];
    });
}

void guide_strip(uint64_t ident, const char *json) {
    NSString *state = @(json);
    dispatch_async(dispatch_get_main_queue(), ^{
        GuideWindow *guide = guideFor(ident);
        if (guide == nil || guide.closed) {
            return;
        }
        [guide.strip callAsyncJavaScript:@"if (window.guideStrip) window.guideStrip.show(JSON.parse(state));"
                               arguments:@{@"state" : state}
                                 inFrame:nil
                          inContentWorld:WKContentWorld.pageWorld
                       completionHandler:nil];
    });
}

void guide_close(uint64_t ident) {
    dispatch_async(dispatch_get_main_queue(), ^{
        [guideFor(ident) dismiss];
    });
}

int guide_load_opening(uint64_t ident, const char *address) {
    NSURL *url = [NSURL URLWithString:@(address)];
    __block BOOL started = NO;
    void (^load)(void) = ^{
        GuideWindow *guide = guideFor(ident);
        if (guide.page != nil && !guide.closed && [url.scheme isEqualToString:@"https"]) {
            [guide loadOpeningPage:url];
            started = YES;
        }
    };
    if (NSThread.isMainThread) {
        load();
    } else {
        dispatch_sync(dispatch_get_main_queue(), load);
    }
    return started;
}

void guide_test_loop(void) {
    @autoreleasepool {
        [NSApplication sharedApplication];
        NSApp.activationPolicy = NSApplicationActivationPolicyProhibited;
        [NSApp run];
    }
}

void guide_test_eval(uint64_t ident, uint64_t token, const char *js, int strip) {
    NSString *script = @(js);
    dispatch_async(dispatch_get_main_queue(), ^{
        GuideWindow *guide = guideFor(ident);
        WKWebView *view = strip ? guide.strip : guide.page;
        guide_test_eval_view(view, token, script);
    });
}

void guide_test_eval_view(WKWebView *view, uint64_t token, NSString *script) {
    if (view == nil) {
        sendString(goGuideEval, token, @"<no window>");
        return;
    }
    [view callAsyncJavaScript:script arguments:@{} inFrame:nil inContentWorld:WKContentWorld.pageWorld completionHandler:^(id result, NSError *error) {
        sendString(goGuideEval, token, error ? @"<error>" : [NSString stringWithFormat:@"%@", result]);
    }];
}

void guide_test_snapshot_views(NSView *content, NSArray<WKWebView *> *views, NSView *overlay, uint64_t token) {
    NSMutableDictionary<NSValue *, NSImage *> *images = [NSMutableDictionary new];
    dispatch_group_t pending = dispatch_group_create();
    for (WKWebView *view in views) {
        NSValue *frame = [NSValue valueWithRect:[view convertRect:view.bounds toView:content]];
        dispatch_group_enter(pending);
        [view takeSnapshotWithConfiguration:nil completionHandler:^(NSImage *image, NSError *error) {
            if (image) images[frame] = image;
            dispatch_group_leave(pending);
        }];
    }
    dispatch_group_notify(pending, dispatch_get_main_queue(), ^{
        NSData *png = nil;
        if (images.count == views.count) {
            NSImage *window = [NSImage imageWithSize:content.bounds.size flipped:NO drawingHandler:^BOOL(NSRect rect) {
                [NSColor.separatorColor setFill];
                NSRectFill(rect);
                for (NSValue *frame in images) [images[frame] drawInRect:frame.rectValue];
                if (overlay) {
                    [overlay layoutSubtreeIfNeeded];
                    NSBitmapImageRep *bitmap = [overlay bitmapImageRepForCachingDisplayInRect:overlay.bounds];
                    if (bitmap) {
                        [overlay cacheDisplayInRect:overlay.bounds toBitmapImageRep:bitmap];
                        [bitmap drawInRect:[overlay convertRect:overlay.bounds toView:content]];
                    }
                }
                return YES;
            }];
            NSBitmapImageRep *bitmap = [NSBitmapImageRep imageRepWithData:window.TIFFRepresentation];
            png = [bitmap representationUsingType:NSBitmapImageFileTypePNG properties:@{}];
        }
        sendString(goGuideEval, token, [png base64EncodedStringWithOptions:0] ?: @"incomplete snapshot");
    });
}

void guide_test_snapshot(uint64_t ident, uint64_t token) {
    dispatch_async(dispatch_get_main_queue(), ^{
        GuideWindow *guide = guideFor(ident);
        if (!guide.strip || !guide.page) {
            sendString(goGuideEval, token, @"no guide to snapshot");
            return;
        }
        guide_test_snapshot_views(guide.window.contentView, @[guide.strip, guide.page], nil, token);
    });
}

void guide_test_set_appearance(NSWindow *window, BOOL dark) {
    window.appearance = [NSAppearance appearanceNamed:dark ? NSAppearanceNameDarkAqua : NSAppearanceNameAqua];
}

void guide_test_appearance(uint64_t ident, int dark) {
    dispatch_sync(dispatch_get_main_queue(), ^{
        NSWindow *window = guideFor(ident).window;
        guide_test_set_appearance(window, dark != 0);
        [window setContentSize:window.contentMinSize];
    });
}

long guide_test_pasteboard(void) {
    return (long)NSPasteboard.generalPasteboard.changeCount;
}

void guide_test_page(uint64_t ident, uint64_t token) {
    dispatch_async(dispatch_get_main_queue(), ^{
        GuideWindow *guide = guideFor(ident);
        WKWebViewConfiguration *configuration = guide.page.configuration;
        sendString(goGuideEval, token, [NSString stringWithFormat:@"persistent=%d userScripts=%lu views=%lu title=%@",
                                                                   configuration.websiteDataStore.isPersistent,
                                                                   (unsigned long)configuration.userContentController.userScripts.count,
                                                                   (unsigned long)guide.window.contentView.subviews.count,
                                                                   guide.window.title]);
    });
}

void guide_test_close_and_check_page(uint64_t ident, uint64_t token) {
    dispatch_async(dispatch_get_main_queue(), ^{
        __weak WKWebView *page;
        @autoreleasepool {
            GuideWindow *guide = guideFor(ident);
            page = guide.page;
            if (!page) {
                sendString(goGuideEval, token, @"missing before close");
                return;
            }
            [guide dismiss];
            if (!guide.closed) {
                sendString(goGuideEval, token, @"did not close");
                return;
            }
        }
        // The main queue can drain several blocks in the same AppKit
        // autorelease pool. Inspect the weak reference on the next event.
        [NSTimer scheduledTimerWithTimeInterval:0 repeats:NO block:^(NSTimer *timer) {
            sendString(goGuideEval, token, page == nil ? @"released" : @"retained");
        }];
    });
}

void guide_test_terminate_page(uint64_t ident, uint64_t token) {
    dispatch_async(dispatch_get_main_queue(), ^{
        GuideWindow *guide = guideFor(ident);
        WKWebView *view = guide.page;
        SEL processIdentifier = NSSelectorFromString(@"_webProcessIdentifier");
        SEL occlusion = NSSelectorFromString(@"_setWindowOcclusionDetectionEnabled:");
        if (guide.anchor == nil || ![view respondsToSelector:processIdentifier] || ![view respondsToSelector:occlusion]) {
            sendString(goGuideEval, token, @"WebKit test selector unavailable");
            return;
        }
        // WebKit reloads a crashed view only when it is visible. In tests
        // another window may cover it, including on the CI desktop.
        ((void (*)(id, SEL, BOOL))[view methodForSelector:occlusion])(view, occlusion, NO);
        [guide.window orderFrontRegardless];
        pid_t pid = ((pid_t (*)(id, SEL))[view methodForSelector:processIdentifier])(view, processIdentifier);
        // Signal only the fixture view's WebContent child. An external
        // termination exercises WebKit's crash policy.
        BOOL stopped = pid > 0 && kill(pid, SIGKILL) == 0;
        sendString(goGuideEval, token, stopped ? @"terminated" : @"could not signal fixture content process");
    });
}
