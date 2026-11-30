#import <AppKit/AppKit.h>
#import <WebKit/WebKit.h>
#include "webkit_darwin.h"
#include "_cgo_export.h"

// The interface loads from broker-app://app/, served from Go's embedded
// files. Only this origin's main frame reaches Go.
static NSString *const appScheme = @"broker-app";
static NSString *const appHost = @"app";
static NSString *const handlerName = @"broker";

typedef void (^BrokerReply)(id reply, NSString *error);

@interface BrokerApp : NSObject <NSApplicationDelegate, WKNavigationDelegate, WKScriptMessageHandlerWithReply, WKURLSchemeHandler>
@property(copy) NSString *title;
@property(strong) NSWindow *window;
@property(strong) WKWebView *webView;
@property(strong) NSMutableDictionary<NSNumber *, BrokerReply> *pending;
@property uint64_t lastID;
@end

static BrokerApp *brokerApp;

static BOOL isAppURL(NSURL *url) {
    return [url.scheme isEqualToString:appScheme] && [url.host isEqualToString:appHost];
}

static NSMenu *mainMenu(NSString *title) {
    NSMenu *bar = [NSMenu new];

    NSMenu *app = [NSMenu new];
    [app addItemWithTitle:[@"Hide " stringByAppendingString:title] action:@selector(hide:) keyEquivalent:@"h"];
    [app addItem:NSMenuItem.separatorItem];
    [app addItemWithTitle:[@"Quit " stringByAppendingString:title] action:@selector(terminate:) keyEquivalent:@"q"];

    // Text fields take Cut, Copy, Paste, and Select All only through menu items.
    NSMenu *edit = [[NSMenu alloc] initWithTitle:@"Edit"];
    [edit addItemWithTitle:@"Undo" action:@selector(undo:) keyEquivalent:@"z"];
    [edit addItemWithTitle:@"Redo" action:@selector(redo:) keyEquivalent:@"Z"];
    [edit addItem:NSMenuItem.separatorItem];
    [edit addItemWithTitle:@"Cut" action:@selector(cut:) keyEquivalent:@"x"];
    [edit addItemWithTitle:@"Copy" action:@selector(copy:) keyEquivalent:@"c"];
    [edit addItemWithTitle:@"Paste" action:@selector(paste:) keyEquivalent:@"v"];
    [edit addItemWithTitle:@"Select All" action:@selector(selectAll:) keyEquivalent:@"a"];

    NSMenu *window = [[NSMenu alloc] initWithTitle:@"Window"];
    [window addItemWithTitle:@"Minimize" action:@selector(performMiniaturize:) keyEquivalent:@"m"];
    [window addItemWithTitle:@"Close" action:@selector(performClose:) keyEquivalent:@"w"];

    for (NSMenu *menu in @[app, edit, window]) {
        NSMenuItem *item = [NSMenuItem new];
        item.submenu = menu;
        [bar addItem:item];
    }
    NSApp.windowsMenu = window;
    return bar;
}

@implementation BrokerApp

- (void)applicationDidFinishLaunching:(NSNotification *)notification {
    WKWebViewConfiguration *configuration = [WKWebViewConfiguration new];
    // The interface keeps nothing between runs: no cookies, storage, or cache on disk.
    configuration.websiteDataStore = WKWebsiteDataStore.nonPersistentDataStore;
    [configuration setURLSchemeHandler:self forURLScheme:appScheme];
    [configuration.userContentController addScriptMessageHandlerWithReply:self contentWorld:WKContentWorld.pageWorld name:handlerName];

    NSRect frame = NSMakeRect(0, 0, 1040, 720);
    self.window = [[NSWindow alloc] initWithContentRect:frame
                                              styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable | NSWindowStyleMaskMiniaturizable | NSWindowStyleMaskResizable
                                                backing:NSBackingStoreBuffered
                                                  defer:NO];
    self.window.title = self.title;
    self.window.contentMinSize = NSMakeSize(640, 480);
    self.window.releasedWhenClosed = NO;

    self.webView = [[WKWebView alloc] initWithFrame:frame configuration:configuration];
    self.webView.navigationDelegate = self;
    self.window.contentView = self.webView;
    [self.webView loadRequest:[NSURLRequest requestWithURL:[NSURL URLWithString:[NSString stringWithFormat:@"%@://%@/index.html", appScheme, appHost]]]];

    [self.window center];
    [self.window makeKeyAndOrderFront:nil];
    if (@available(macOS 14, *)) {
        [NSApp activate];
    } else {
        [NSApp activateIgnoringOtherApps:YES];
    }
}

- (BOOL)applicationShouldTerminateAfterLastWindowClosed:(NSApplication *)sender {
    return YES;
}

// The view shows only the app's own pages. A link the user clicks to an
// https page opens in the user's browser; every other navigation stops.
- (void)webView:(WKWebView *)webView decidePolicyForNavigationAction:(WKNavigationAction *)action decisionHandler:(void (^)(WKNavigationActionPolicy))decisionHandler {
    NSURL *url = action.request.URL;
    if (isAppURL(url)) {
        decisionHandler(WKNavigationActionPolicyAllow);
        return;
    }
    if (action.navigationType == WKNavigationTypeLinkActivated && [url.scheme isEqualToString:@"https"]) {
        [NSWorkspace.sharedWorkspace openURL:url];
    }
    decisionHandler(WKNavigationActionPolicyCancel);
}

- (void)webView:(WKWebView *)webView startURLSchemeTask:(id<WKURLSchemeTask>)task {
    NSURL *url = task.request.URL;
    void *bytes = NULL;
    size_t length = 0;
    char *mime = NULL;
    if (!isAppURL(url) || url.path.length < 2 ||
        !goWebkitAsset((char *)[url.path substringFromIndex:1].UTF8String, &bytes, &length, &mime)) {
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

- (void)userContentController:(WKUserContentController *)controller
      didReceiveScriptMessage:(WKScriptMessage *)message
                 replyHandler:(BrokerReply)replyHandler {
    WKSecurityOrigin *origin = message.frameInfo.securityOrigin;
    if (!message.frameInfo.isMainFrame || ![origin.protocol isEqualToString:appScheme] ||
        ![origin.host isEqualToString:appHost] || ![message.body isKindOfClass:NSString.class]) {
        replyHandler(nil, @"The app refused this message.");
        return;
    }
    NSData *data = [(NSString *)message.body dataUsingEncoding:NSUTF8StringEncoding];
    uint64_t identifier = ++self.lastID;
    self.pending[@(identifier)] = replyHandler;
    goWebkitMessage(identifier, (void *)data.bytes, data.length);
}

@end

void webkit_run(const char *title) {
    @autoreleasepool {
        [NSApplication sharedApplication];
        NSApp.activationPolicy = NSApplicationActivationPolicyRegular;
        brokerApp = [BrokerApp new];
        brokerApp.title = @(title);
        brokerApp.pending = [NSMutableDictionary new];
        NSApp.mainMenu = mainMenu(brokerApp.title);
        NSApp.delegate = brokerApp;
        [NSApp run];
    }
}

void webkit_reply(uint64_t identifier, const void *bytes, size_t length) {
    NSString *reply = [[NSString alloc] initWithBytes:bytes length:length encoding:NSUTF8StringEncoding];
    dispatch_async(dispatch_get_main_queue(), ^{
        BrokerReply handler = brokerApp.pending[@(identifier)];
        [brokerApp.pending removeObjectForKey:@(identifier)];
        if (handler) {
            handler(reply, nil);
        }
    });
}
