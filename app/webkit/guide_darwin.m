#import <AppKit/AppKit.h>
#import <Network/Network.h>
#import <WebKit/WebKit.h>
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

@interface GuideWindow : NSObject <NSWindowDelegate, WKNavigationDelegate, WKUIDelegate, WKScriptMessageHandler, WKURLSchemeHandler>
@property uint64_t ident;
@property(copy) NSString *title;
@property(strong) NSWindow *window;
@property(strong) WKWebView *strip;
@property(strong) WKWebView *page;
@property(strong) WKContentWorld *world;
@property(strong) NSTimer *timer;
@property(strong) NSData *anchor;
@property BOOL closed;
@end

static NSMutableDictionary<NSNumber *, GuideWindow *> *guides;

static GuideWindow *guideFor(uint64_t ident) {
    return guides[@(ident)];
}

static void sendString(void (*send)(uint64_t, void *, size_t), uint64_t ident, NSString *text) {
    NSData *data = [text dataUsingEncoding:NSUTF8StringEncoding];
    send(ident, (void *)data.bytes, data.length);
}

@implementation GuideWindow

- (void)openURL:(NSURL *)url start:(NSString *)start visible:(BOOL)visible proxyPort:(int)proxyPort {
    // The strip: the app's own view.
    WKWebViewConfiguration *stripConfiguration = [WKWebViewConfiguration new];
    stripConfiguration.websiteDataStore = WKWebsiteDataStore.nonPersistentDataStore;
    [stripConfiguration setURLSchemeHandler:self forURLScheme:stripScheme];
    [stripConfiguration.userContentController addScriptMessageHandler:self contentWorld:WKContentWorld.pageWorld name:stripHandler];

    // The page: the provider's own page, in a data store that lives in
    // memory and ends with this window.
    self.world = [WKContentWorld worldWithName:@"guide"];
    WKWebViewConfiguration *pageConfiguration = [WKWebViewConfiguration new];
    if (start != nil) {
        [pageConfiguration.userContentController addUserScript:[[WKUserScript alloc] initWithSource:start
                                                                                       injectionTime:WKUserScriptInjectionTimeAtDocumentStart
                                                                                    forMainFrameOnly:YES
                                                                                      inContentWorld:self.world]];
    }
    pageConfiguration.websiteDataStore = WKWebsiteDataStore.nonPersistentDataStore;
    pageConfiguration.preferences.javaScriptCanOpenWindowsAutomatically = NO;
    if (proxyPort > 0) {
        if (@available(macOS 14, *)) {
            nw_endpoint_t endpoint = nw_endpoint_create_host("127.0.0.1", [NSString stringWithFormat:@"%d", proxyPort].UTF8String);
            pageConfiguration.websiteDataStore.proxyConfigurations = @[ nw_proxy_config_create_http_connect(endpoint, NULL) ];
        }
    }

    NSRect frame = NSMakeRect(0, 0, 1100, 820);
    self.window = [[NSWindow alloc] initWithContentRect:frame
                                              styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable | NSWindowStyleMaskMiniaturizable | NSWindowStyleMaskResizable
                                                backing:NSBackingStoreBuffered
                                                  defer:NO];
    self.window.releasedWhenClosed = NO;
    self.window.delegate = self;
    self.window.contentMinSize = NSMakeSize(640, 480);
    self.window.title = self.title;

    NSView *content = [[NSView alloc] initWithFrame:frame];
    self.strip = [[WKWebView alloc] initWithFrame:NSMakeRect(0, frame.size.height - stripHeight, frame.size.width, stripHeight) configuration:stripConfiguration];
    self.strip.autoresizingMask = NSViewWidthSizable | NSViewMinYMargin;
    self.strip.navigationDelegate = self;
    self.page = [[WKWebView alloc] initWithFrame:NSMakeRect(0, 0, frame.size.width, frame.size.height - stripHeight) configuration:pageConfiguration];
    self.page.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
    self.page.navigationDelegate = self;
    self.page.UIDelegate = self;
    self.page.allowsLinkPreview = NO;
    [self.page addObserver:self forKeyPath:@"URL" options:NSKeyValueObservingOptionNew context:NULL];
    [content addSubview:self.page];
    [content addSubview:self.strip];
    self.window.contentView = content;

    [self.strip loadRequest:[NSURLRequest requestWithURL:[NSURL URLWithString:[NSString stringWithFormat:@"%@://%@/index.html", stripScheme, stripHost]]]];
    [self.page loadRequest:[NSURLRequest requestWithURL:url]];

    // Read the page again each second, so a field the user sets counts.
    uint64_t ident = self.ident;
    self.timer = [NSTimer scheduledTimerWithTimeInterval:1.0 repeats:YES block:^(NSTimer *timer) {
        goGuideTick(ident);
    }];
    if (visible) {
        [self.window center];
        [self.window makeKeyAndOrderFront:nil];
    }
}

- (void)observeValueForKeyPath:(NSString *)keyPath ofObject:(id)object change:(NSDictionary *)change context:(void *)context {
    if (object != self.page || self.closed) {
        return;
    }
    NSURL *url = self.page.URL;
    self.window.title = url.host.length ? [NSString stringWithFormat:@"%@ · %@", self.title, url.host] : self.title;
    sendString(goGuideNavigated, self.ident, url.absoluteString ?: @"");
    if (!self.page.isLoading) {
        goGuideLoaded(self.ident); // A same-document navigation finishes at once.
    }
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
    decisionHandler(https || subframeAbout ? WKNavigationActionPolicyAllow : WKNavigationActionPolicyCancel);
}

- (void)webView:(WKWebView *)webView decidePolicyForNavigationResponse:(WKNavigationResponse *)response decisionHandler:(void (^)(WKNavigationResponsePolicy))decisionHandler {
    decisionHandler(response.canShowMIMEType ? WKNavigationResponsePolicyAllow : WKNavigationResponsePolicyCancel);
}

- (void)webView:(WKWebView *)webView didFinishNavigation:(WKNavigation *)navigation {
    if (webView == self.page && !self.closed) {
        goGuideLoaded(self.ident);
    }
}

// A link that opens a new window opens in the page view, if it is HTTPS.
- (WKWebView *)webView:(WKWebView *)webView createWebViewWithConfiguration:(WKWebViewConfiguration *)configuration forNavigationAction:(WKNavigationAction *)action windowFeatures:(WKWindowFeatures *)features {
    if (webView == self.page && [action.request.URL.scheme isEqualToString:@"https"]) {
        [self.page loadRequest:action.request];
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
    NSURL *url = task.request.URL;
    void *bytes = NULL;
    size_t length = 0;
    char *mime = NULL;
    if (!isStripURL(url) || url.path.length < 2 ||
        !goGuideAsset((char *)[url.path substringFromIndex:1].UTF8String, &bytes, &length, &mime)) {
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

- (void)webView:(WKWebView *)webView stopURLSchemeTask:(id<WKURLSchemeTask>)task {
}

- (void)windowWillClose:(NSNotification *)notification {
    if (self.closed) {
        return;
    }
    self.closed = YES;
    [self.timer invalidate];
    [self.page removeObserver:self forKeyPath:@"URL"];
    [self.page stopLoading];
    [self.strip.configuration.userContentController removeAllScriptMessageHandlers];
    [guides removeObjectForKey:@(self.ident)];
    goGuideClosed(self.ident);
}

@end

void guide_open(uint64_t ident, const char *title, const char *url, const char *start, int visible, const void *anchor, size_t anchorLength, int proxyPort) {
    NSString *windowTitle = @(title);
    NSURL *address = [NSURL URLWithString:@(url)];
    NSString *startScript = start ? @(start) : nil;
    NSData *trusted = anchor ? [NSData dataWithBytes:anchor length:anchorLength] : nil;
    dispatch_async(dispatch_get_main_queue(), ^{
        if (guides == nil) {
            guides = [NSMutableDictionary new];
        }
        GuideWindow *guide = [GuideWindow new];
        guide.ident = ident;
        guide.title = windowTitle;
        guide.anchor = trusted;
        guides[@(ident)] = guide;
        [guide openURL:address start:startScript visible:visible proxyPort:proxyPort];
    });
}

void guide_call(uint64_t ident, uint64_t seq, const char *body, const char *input) {
    NSString *function = @(body);
    NSString *argument = @(input);
    dispatch_async(dispatch_get_main_queue(), ^{
        GuideWindow *guide = guideFor(ident);
        if (guide == nil || guide.closed) {
            return;
        }
        [guide.page callAsyncJavaScript:function arguments:@{@"input" : argument} inFrame:nil inContentWorld:guide.world completionHandler:^(id result, NSError *error) {
            if (guide.closed) {
                return;
            }
            if (error != nil || ![result isKindOfClass:NSString.class]) {
                goGuideResult(ident, seq, NULL, 0, 0);
                return;
            }
            NSData *data = [(NSString *)result dataUsingEncoding:NSUTF8StringEncoding];
            goGuideResult(ident, seq, (void *)data.bytes, data.length, 1);
        }];
    });
}

void guide_run(uint64_t ident, uint64_t token, const char *body, const char *input) {
    NSString *function = @(body);
    NSString *argument = @(input);
    dispatch_async(dispatch_get_main_queue(), ^{
        GuideWindow *guide = guideFor(ident);
        if (guide == nil || guide.closed) {
            goGuideRun(token, NULL, 0, 0);
            return;
        }
        [guide.page callAsyncJavaScript:function arguments:@{@"input" : argument} inFrame:nil inContentWorld:guide.world completionHandler:^(id result, NSError *error) {
            if (error != nil || ![result isKindOfClass:NSString.class]) {
                goGuideRun(token, NULL, 0, 0);
                return;
            }
            NSData *data = [(NSString *)result dataUsingEncoding:NSUTF8StringEncoding];
            goGuideRun(token, (void *)data.bytes, data.length, 1);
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
        [guideFor(ident).window close];
    });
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
        if (guide == nil) {
            sendString(goGuideEval, token, @"<no window>");
            return;
        }
        WKWebView *view = strip ? guide.strip : guide.page;
        [view callAsyncJavaScript:script arguments:@{} inFrame:nil inContentWorld:WKContentWorld.pageWorld completionHandler:^(id result, NSError *error) {
            sendString(goGuideEval, token, error ? @"<error>" : [NSString stringWithFormat:@"%@", result]);
        }];
    });
}

long guide_test_pasteboard(void) {
    return (long)NSPasteboard.generalPasteboard.changeCount;
}

void guide_test_page(uint64_t ident, uint64_t token) {
    dispatch_async(dispatch_get_main_queue(), ^{
        GuideWindow *guide = guideFor(ident);
        WKWebViewConfiguration *configuration = guide.page.configuration;
        sendString(goGuideEval, token, [NSString stringWithFormat:@"persistent=%d userScripts=%lu title=%@",
                                                                  configuration.websiteDataStore.isPersistent,
                                                                  (unsigned long)configuration.userContentController.userScripts.count,
                                                                  guide.window.title]);
    });
}
